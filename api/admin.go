package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"mime"
	"net/http"
	"os"
	"strings"
)

const (
	minAdminTokenLength = 32
	maxStockAdjustment  = 1000
)

func adminTokenFromEnv() (string, error) {
	token := strings.TrimSpace(os.Getenv("ADMIN_TOKEN"))
	if token != "" && len(token) < minAdminTokenLength {
		return "", fmt.Errorf("ADMIN_TOKEN must be at least %d characters", minAdminTokenLength)
	}
	return token, nil
}

// without a token the admin routes do not exist
func (s *checkoutServer) registerAdmin(mux *http.ServeMux, token string) {
	if token == "" {
		return
	}
	mux.HandleFunc("GET /api/admin/stock", requireToken(token, s.handleStock))
	mux.HandleFunc("POST /api/admin/stock", requireToken(token, s.handleAdjustStock))
	mux.HandleFunc("POST /api/admin/shop", requireToken(token, s.handleSetShop))
	mux.HandleFunc("GET /api/admin/delivery-people", requireToken(token, s.handleDeliveryPeople))
	mux.HandleFunc("POST /api/admin/delivery-people", requireToken(token, s.handleSaveDeliveryPerson))
}

func requireToken(token string, next http.HandlerFunc) http.HandlerFunc {
	want := sha256.Sum256([]byte("Bearer " + token))
	return func(w http.ResponseWriter, r *http.Request) {
		// hashing first keeps the comparison constant time whatever the length sent
		got := sha256.Sum256([]byte(r.Header.Get("Authorization")))
		if subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			writeError(w, http.StatusUnauthorized, "Token invalide.")
			return
		}
		next(w, r)
	}
}

func (s *checkoutServer) handleAdjustStock(w http.ResponseWriter, r *http.Request) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "Le format JSON est requis.")
		return
	}

	var adjustment checkoutItem
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&adjustment); err != nil {
		writeError(w, http.StatusBadRequest, "La requête est invalide.")
		return
	}
	_, known := catalog[adjustment.ProductID]
	if !known || adjustment.Quantity == 0 || adjustment.Quantity < -maxStockAdjustment || adjustment.Quantity > maxStockAdjustment {
		writeError(w, http.StatusBadRequest, "Produit ou quantité invalide.")
		return
	}

	if err := s.stock.move(r.Context(), []checkoutItem{adjustment}, "manual", ""); err != nil {
		if errors.Is(err, errInsufficientStock) {
			writeError(w, http.StatusConflict, "Le stock ne peut pas être négatif.")
			return
		}
		log.Printf("adjust stock: %v", err)
		writeError(w, http.StatusInternalServerError, "Modification impossible.")
		return
	}
	s.handleStock(w, &http.Request{Method: http.MethodGet})
}
