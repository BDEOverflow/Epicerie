package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	paymentWindow = 30 * time.Minute
	// longer than the payment window, so a payment made at the last minute can still come back
	holdDuration = time.Hour
)

// an online order waits here until the buyer comes back from SumUp
type heldOrder struct {
	Order      checkoutRequest `json:"order"`
	TotalCents int             `json:"total_cents"`
	CheckoutID string          `json:"checkout_id"`
	// a sent order is kept until it expires, so the returning buyer still gets their page
	Sent bool `json:"sent"`
	// set once SumUp refunded the buyer, so refusing twice cannot refund twice
	Refunded bool `json:"refunded"`
}

var (
	errUnknownOrder = errors.New("unknown order")
	errNotPaid      = errors.New("order not paid")
	errNotSent      = errors.New("order not sent")
)

type confirmedOrder struct {
	Name string `json:"name"`
	Room string `json:"room"`
}

func publicURLFromEnv() (string, error) {
	publicURL := strings.TrimRight(strings.TrimSpace(os.Getenv("PUBLIC_URL")), "/")
	parsed, err := url.Parse(publicURL)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return "", errors.New("PUBLIC_URL must be the site address, required with SumUp")
	}
	return publicURL, nil
}

func (s *stockStore) holdOrder(ctx context.Context, token string, held heldOrder, expiresAt time.Time) error {
	payload, err := json.Marshal(held)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO held_orders (token, payload, expires_at) VALUES (?, ?, ?)
		ON CONFLICT (token) DO UPDATE SET payload = excluded.payload, expires_at = excluded.expires_at`,
		token, string(payload), expiresAt.Unix())
	return err
}

func (s *stockStore) heldOrder(ctx context.Context, token string) (heldOrder, time.Time, error) {
	var held heldOrder
	var payload []byte
	var expiresAt int64
	err := s.db.QueryRowContext(ctx, `SELECT payload, expires_at FROM held_orders WHERE token = ?`, token).Scan(&payload, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return held, time.Time{}, errUnknownOrder
	}
	if err != nil {
		return held, time.Time{}, err
	}
	return held, time.Unix(expiresAt, 0), json.Unmarshal(payload, &held)
}

func (s *stockStore) orderToken(ctx context.Context, checkoutID string) (string, error) {
	var token string
	err := s.db.QueryRowContext(ctx, `SELECT token FROM held_orders WHERE json_extract(payload, '$.checkout_id') = ?`, checkoutID).Scan(&token)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errUnknownOrder
	}
	return token, err
}

func (s *stockStore) dropOrder(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM held_orders WHERE token = ?`, token)
	return err
}

// releaseExpired gives back the stock of payments nobody finished and forgets the buyer
func (s *stockStore) releaseExpired(ctx context.Context, now time.Time) error {
	rows, err := s.db.QueryContext(ctx, `DELETE FROM held_orders WHERE expires_at <= ? RETURNING token, payload`, now.Unix())
	if err != nil {
		return err
	}
	defer rows.Close()

	expired := map[string][]byte{}
	for rows.Next() {
		var token string
		var payload []byte
		if err := rows.Scan(&token, &payload); err != nil {
			return err
		}
		expired[token] = payload
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for token, payload := range expired {
		var held heldOrder
		if err := json.Unmarshal(payload, &held); err != nil {
			return err
		}
		if held.Sent {
			continue
		}
		if err := s.move(ctx, held.Order.Items, "release", token); err != nil {
			return err
		}
	}
	return nil
}

func (s *checkoutServer) releaseExpired(ctx context.Context) {
	if err := s.stock.releaseExpired(context.WithoutCancel(ctx), time.Now()); err != nil {
		log.Printf("release expired orders: %v", err)
	}
}

// settle announces an online order once SumUp says it is paid, whoever asks first
func (s *checkoutServer) settle(ctx context.Context, token string) (heldOrder, error) {
	// the webhook and the returning buyer often arrive together
	s.settling.Lock()
	defer s.settling.Unlock()

	held, expiresAt, err := s.stock.heldOrder(ctx, token)
	if err != nil || held.Sent {
		return held, err
	}
	if s.paymentProvider == nil {
		return held, errNotPaid
	}
	paid, err := s.paymentProvider.IsPaid(ctx, held.CheckoutID)
	if err != nil {
		return held, fmt.Errorf("check payment: %w", err)
	}
	if !paid {
		return held, errNotPaid
	}

	if s.notifier != nil {
		if err := s.notifier.NotifyOrder(ctx, held.Order, held.TotalCents, token); err != nil {
			// the buyer has paid: keep the order for a retry
			if holdError := s.stock.holdOrder(ctx, token, held, time.Now().Add(24*time.Hour)); holdError != nil {
				log.Printf("keep order %s: %v", token, holdError)
			}
			return held, fmt.Errorf("%w: %w", errNotSent, err)
		}
	}
	held.Sent = true
	return held, s.stock.holdOrder(ctx, token, held, expiresAt)
}

// RefundOrder gives back the money of a refused online order, once. Cash orders
// and forgotten order records have nothing to refund.
func (s *checkoutServer) RefundOrder(ctx context.Context, orderRef string) error {
	// a refund must not race a settle or another refusal of the same order
	s.settling.Lock()
	defer s.settling.Unlock()

	held, expiresAt, err := s.stock.heldOrder(ctx, orderRef)
	if err != nil {
		return err
	}
	if held.CheckoutID == "" || held.Refunded {
		return nil
	}
	refunder, ok := s.paymentProvider.(paymentRefunder)
	if !ok {
		return errors.New("payment provider cannot refund")
	}
	if err := refunder.RefundPayment(ctx, held.CheckoutID); err != nil {
		return fmt.Errorf("refund %s: %w", orderRef, err)
	}
	held.Refunded = true
	return s.stock.holdOrder(ctx, orderRef, held, expiresAt)
}

func (s *checkoutServer) handleConfirm(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Token string `json:"token"`
	}
	if !decodeSmallJSON(w, r, &request) {
		return
	}

	s.releaseExpired(r.Context())
	held, err := s.settle(context.WithoutCancel(r.Context()), request.Token)
	switch {
	case errors.Is(err, errUnknownOrder):
		writeError(w, http.StatusNotFound, "Commande expirée. Si tu as payé sans être livré, contacte le BDE.")
	case errors.Is(err, errNotPaid):
		writeError(w, http.StatusPaymentRequired, "Paiement pas encore confirmé. Réessaie dans un instant.")
	case err != nil:
		log.Printf("confirm order: %v", err)
		writeError(w, http.StatusBadGateway, "Impossible de confirmer la commande. Réessaie dans un instant.")
	default:
		writeJSON(w, http.StatusOK, confirmedOrder{Name: held.Order.Name, Room: held.Order.Room})
	}
}

// SumUp does not sign these calls, so the body only says which checkout to look up
func (s *checkoutServer) handleSumUpWebhook(w http.ResponseWriter, r *http.Request) {
	var event struct {
		EventType string `json:"event_type"`
		ID        string `json:"id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&event); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if event.EventType != "CHECKOUT_STATUS_CHANGED" || event.ID == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	ctx := context.WithoutCancel(r.Context())
	token, err := s.stock.orderToken(ctx, event.ID)
	if err == nil {
		_, err = s.settle(ctx, token)
	}
	if err != nil && !errors.Is(err, errUnknownOrder) && !errors.Is(err, errNotPaid) {
		log.Printf("SumUp webhook: %v", err)
		// anything but a 2xx makes SumUp try again
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func decodeSmallJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "Le format JSON est requis.")
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "La requête est invalide.")
		return false
	}
	return true
}
