package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/joho/godotenv"
)

type product struct {
	name       string
	priceCents int
}

var catalog = map[string]product{
	"kinder-bueno-white":           {name: "Kinder Bueno White", priceCents: 100},
	"madeleine":                    {name: "Madeleines", priceCents: 100},
	"m-and-ms":                     {name: "M&Ms", priceCents: 100},
	"coca-cola":                    {name: "Coca-Cola", priceCents: 100},
	"oasis-tropical":               {name: "Oasis Tropical", priceCents: 100},
	"fuze-tea":                     {name: "Fuze Tea", priceCents: 100},
	"lipton-watermelon-mint":       {name: "Lipton Pastèque Menthe", priceCents: 100},
	"red-bull":                     {name: "Red Bull", priceCents: 150},
	"red-bull-ice":                 {name: "Red Bull Mûre Givrée & Vanille", priceCents: 150},
	"monster-ultra-zero":           {name: "Monster Energy Ultra Zéro", priceCents: 200},
	"kinder-bueno":                 {name: "Kinder Bueno", priceCents: 100},
	"oasis-pomme-cassis-framboise": {name: "Oasis Pomme Cassis Framboise", priceCents: 100},
	"red-bull-juneberry":           {name: "Red Bull Juneberry", priceCents: 150},
	"freedent-menthe-verte":        {name: "Freedent Chewing-Gum menthe verte sans sucre", priceCents: 100},
}

// paying buyer's choice of delivery person, never free: the price always includes the supplement below
const deliveryPersonSupplementCents = 50

// the only names the checkout, the Discord card and the total ever see: anything else is refused
var deliveryPeople = []string{
	"Noé", "Jules", "Bassirou", "Julien", "Mazz", "Léo", "Adrien", "Dragos", "Younes", "Evanne", "Mathieu", "Enzo", "Christophe",
}

func validDeliveryPerson(deliveryPerson string) bool {
	return slices.Contains(deliveryPeople, deliveryPerson)
}

type checkoutItem struct {
	ProductID string `json:"product_id"`
	Quantity  int    `json:"quantity"`
}

type checkoutRequest struct {
	Name          string         `json:"name"`
	Room          string         `json:"room"`
	PaymentMethod string         `json:"payment_method"`
	Items         []checkoutItem `json:"items"`
	// empty when the buyer has no preference; otherwise one of the deliveryPeople list, checked server-side
	DeliveryPerson string `json:"delivery_person"`
}

type paymentLinkRequest struct {
	AmountCents int
	Currency    string
	Description string
	RedirectURL string
	WebhookURL  string
	ValidUntil  time.Time
}

type paymentLinkProvider interface {
	CreatePaymentLink(context.Context, paymentLinkRequest) (paymentLink, error)
	IsPaid(context.Context, string) (bool, error)
}

type paymentLink struct {
	ID  string
	URL string
}

// paymentRefunder is the optional capability of giving money back, implemented by sumUpProvider
type paymentRefunder interface {
	RefundPayment(context.Context, string) error
}

type checkoutServer struct {
	settling        sync.Mutex
	publicURL       string
	onShopChange    func()
	notifier        orderNotifier
	stock           *stockStore
	paymentProvider paymentLinkProvider
}

type checkoutResponse struct {
	Status     string `json:"status"`
	TotalCents int    `json:"total_cents"`
	PaymentURL string `json:"payment_url,omitempty"`
}

func main() {
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		log.Fatalf("load local environment: %v", err)
	}

	databasePath := os.Getenv("DB_PATH")
	if databasePath == "" {
		databasePath = "epicerie.db"
	}
	stock, err := openStockStore(databasePath)
	if err != nil {
		log.Fatal(err)
	}
	defer stock.db.Close()

	if len(os.Args) > 1 {
		if err := runStockCommand(context.Background(), stock, os.Args[1:], os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}

	paymentProvider, err := newSumUpProviderFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	adminToken, err := adminTokenFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	server := &checkoutServer{stock: stock, paymentProvider: paymentProvider}
	if paymentProvider != nil {
		if server.publicURL, err = publicURLFromEnv(); err != nil {
			log.Fatal(err)
		}
	}
	bot, err := newShopBotFromEnv(stock)
	if err != nil {
		log.Fatal(err)
	}
	if bot != nil {
		server.notifier = bot
		bot.refunder = server
		server.onShopChange = bot.refresh
		go bot.start()
		defer bot.session.Close()
	} else if os.Getenv("DISCORD_WEBHOOK_URL") != "" {
		// an old configuration would otherwise accept orders and send them nowhere
		log.Fatal("DISCORD_WEBHOOK_URL is no longer used: set DISCORD_BOT_TOKEN and DISCORD_CHANNEL_ID")
	} else {
		log.Print("Discord bot is not configured: orders are not sent anywhere")
	}
	mux := http.NewServeMux()
	server.registerAdmin(mux, adminToken)
	mux.HandleFunc("/healthz", healthHandler)
	mux.HandleFunc("/api/checkout", server.handleCheckout)
	mux.HandleFunc("POST /api/checkout/confirm", server.handleConfirm)
	mux.HandleFunc("POST /api/sumup/webhook", server.handleSumUpWebhook)
	mux.HandleFunc("/api/stock", server.handleStock)
	mux.HandleFunc("GET /api/shop", server.handleShop)

	address := os.Getenv("LISTEN_ADDR")
	if address == "" {
		address = "127.0.0.1:8080"
	}

	httpServer := &http.Server{
		Addr:              address,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("checkout API listening on %s", address)
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "Méthode non autorisée.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *checkoutServer) handleStock(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "Méthode non autorisée.")
		return
	}
	s.releaseExpired(r.Context())
	levels, err := s.stock.levels(r.Context())
	if err != nil {
		log.Printf("read stock: %v", err)
		writeError(w, http.StatusInternalServerError, "Stock indisponible.")
		return
	}
	writeJSON(w, http.StatusOK, levels)
}

func (s *checkoutServer) handleCheckout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "Méthode non autorisée.")
		return
	}

	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "Le format JSON est requis.")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var request checkoutRequest
	if err := decoder.Decode(&request); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			writeError(w, http.StatusRequestEntityTooLarge, "La requête est trop volumineuse.")
			return
		}
		writeError(w, http.StatusBadRequest, "La requête est invalide.")
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "La requête doit contenir un seul objet JSON.")
		return
	}

	request.Name = strings.TrimSpace(request.Name)
	request.Room = strings.TrimSpace(request.Room)
	if err := validateBuyer(request.Name, request.Room); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	request.DeliveryPerson = strings.TrimSpace(request.DeliveryPerson)
	if request.DeliveryPerson != "" && !validDeliveryPerson(request.DeliveryPerson) {
		writeError(w, http.StatusBadRequest, "Le livreur choisi est invalide.")
		return
	}

	total, err := calculateTotal(request.Items)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// the supplement is only ever added server-side, from the validated delivery person above
	if request.DeliveryPerson != "" {
		total += deliveryPersonSupplementCents
	}

	if request.PaymentMethod != "cash" && request.PaymentMethod != "online" {
		writeError(w, http.StatusBadRequest, "Le mode de paiement est invalide.")
		return
	}
	if request.PaymentMethod == "online" && s.paymentProvider == nil {
		writeError(w, http.StatusServiceUnavailable, "Le paiement en ligne SumUp n’est pas encore configuré.")
		return
	}

	open, err := s.stock.isOpen(r.Context())
	if err != nil {
		log.Printf("read shop state: %v", err)
		writeError(w, http.StatusInternalServerError, "Impossible de préparer la commande.")
		return
	}
	if !open {
		writeError(w, http.StatusServiceUnavailable, "La boutique est fermée, elle réouvre demain matin.")
		return
	}

	s.releaseExpired(r.Context())
	orderRef, err := newCheckoutReference()
	if err != nil {
		log.Printf("generate order reference: %v", err)
		writeError(w, http.StatusInternalServerError, "Impossible de préparer la commande.")
		return
	}
	if err := s.stock.move(r.Context(), negated(request.Items), "sale", orderRef); err != nil {
		if errors.Is(err, errInsufficientStock) {
			writeError(w, http.StatusConflict, "Stock insuffisant : vérifie ton panier.")
			return
		}
		log.Printf("take stock: %v", err)
		writeError(w, http.StatusInternalServerError, "Impossible de préparer la commande.")
		return
	}

	if request.PaymentMethod == "online" {
		held := heldOrder{Order: request, TotalCents: total}
		if err := s.stock.holdOrder(r.Context(), orderRef, held, time.Now().Add(holdDuration)); err != nil {
			log.Printf("hold order: %v", err)
			s.releaseStock(request.Items, orderRef)
			writeError(w, http.StatusInternalServerError, "Impossible de préparer la commande.")
			return
		}
		link, err := s.paymentProvider.CreatePaymentLink(r.Context(), paymentLinkRequest{
			AmountCents: total,
			Currency:    "EUR",
			Description: "Commande snacks et boissons",
			RedirectURL: s.publicURL + "/?commande=" + url.QueryEscape(orderRef),
			ValidUntil:  time.Now().Add(paymentWindow),
			WebhookURL:  s.webhookURL(),
		})
		if err != nil {
			log.Printf("SumUp checkout creation failed: %v", err)
			s.cancelHeldOrder(request.Items, orderRef)
			writeError(w, http.StatusBadGateway, "Impossible de créer le lien de paiement.")
			return
		}
		paymentURL := link.URL
		parsedURL, err := url.ParseRequestURI(paymentURL)
		if err != nil || parsedURL.Scheme != "https" || parsedURL.Host == "" || parsedURL.User != nil {
			s.cancelHeldOrder(request.Items, orderRef)
			writeError(w, http.StatusBadGateway, "Le fournisseur a renvoyé un lien de paiement invalide.")
			return
		}
		held.CheckoutID = link.ID
		if err := s.stock.holdOrder(r.Context(), orderRef, held, time.Now().Add(holdDuration)); err != nil {
			log.Printf("hold order: %v", err)
			s.cancelHeldOrder(request.Items, orderRef)
			writeError(w, http.StatusInternalServerError, "Impossible de préparer la commande.")
			return
		}
		writeJSON(w, http.StatusOK, checkoutResponse{
			Status:     "payment_pending",
			TotalCents: total,
			PaymentURL: paymentURL,
		})
		return
	}

	if !s.notifyOrder(w, r, request, total, orderRef) {
		return
	}
	writeJSON(w, http.StatusOK, checkoutResponse{
		Status:     "accepted",
		TotalCents: total,
	})
}

// orders are stored nowhere else, so an order the BDE never received is refused
func (s *checkoutServer) notifyOrder(w http.ResponseWriter, r *http.Request, order checkoutRequest, total int, orderRef string) bool {
	if s.notifier == nil {
		return true
	}
	if err := s.notifier.NotifyOrder(context.WithoutCancel(r.Context()), order, total, orderRef); err != nil {
		log.Printf("notify order %s: %v", orderRef, err)
		s.releaseStock(order.Items, orderRef)
		writeError(w, http.StatusBadGateway, "La commande n’a pas pu être transmise au BDE. Réessaie.")
		return false
	}
	return true
}

func (s *checkoutServer) cancelHeldOrder(items []checkoutItem, orderRef string) {
	if err := s.stock.dropOrder(context.Background(), orderRef); err != nil {
		log.Printf("cancel order %s: %v", orderRef, err)
		return
	}
	s.releaseStock(items, orderRef)
}

// SumUp can only call a public HTTPS address, so local development relies on the buyer returning
func (s *checkoutServer) webhookURL() string {
	if !strings.HasPrefix(s.publicURL, "https://") {
		return ""
	}
	return s.publicURL + "/api/sumup/webhook"
}

func (s *checkoutServer) releaseStock(items []checkoutItem, orderRef string) {
	// the buyer may have disconnected, the stock must come back anyway
	if err := s.stock.move(context.Background(), items, "release", orderRef); err != nil {
		log.Printf("release stock for %s: %v", orderRef, err)
	}
}

func validateBuyer(name, room string) error {
	if utf8.RuneCountInString(name) < 2 || utf8.RuneCountInString(name) > 80 || !validName(name) {
		return errors.New("Indique un nom valide (2 à 80 caractères).")
	}
	if room == "" || utf8.RuneCountInString(room) > 40 || strings.IndexFunc(room, unicode.IsControl) != -1 {
		return errors.New("Indique une salle valide (40 caractères maximum).")
	}
	return nil
}

func validName(name string) bool {
	for _, character := range name {
		if !unicode.IsControl(character) && (unicode.IsLetter(character) || unicode.IsMark(character) || unicode.IsSpace(character)) {
			continue
		}
		switch character {
		case '\'', '’', '-', '.':
			continue
		default:
			return false
		}
	}
	return true
}

func calculateTotal(items []checkoutItem) (int, error) {
	if len(items) == 0 || len(items) > len(catalog) {
		return 0, errors.New("Le panier est vide ou invalide.")
	}

	seen := make(map[string]struct{}, len(items))
	total := 0
	for _, item := range items {
		product, exists := catalog[item.ProductID]
		if !exists {
			return 0, errors.New("Un article du panier n’existe pas.")
		}
		if _, duplicate := seen[item.ProductID]; duplicate {
			return 0, errors.New("Un article apparaît plusieurs fois dans le panier.")
		}
		if item.Quantity < 1 || item.Quantity > 20 {
			return 0, errors.New("La quantité d’un article doit être comprise entre 1 et 20.")
		}
		seen[item.ProductID] = struct{}{}
		total += product.priceCents * item.Quantity
	}
	return total, nil
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, struct {
		Error string `json:"error"`
	}{Error: message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("failed to encode API response: %v", err)
	}
}
