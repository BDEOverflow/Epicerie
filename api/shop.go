package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"mime"
	"net/http"
)

type shopState struct {
	Open *bool `json:"open"`
}

// the shop is open until someone closes it
func (s *stockStore) isOpen(ctx context.Context) (bool, error) {
	var open bool
	err := s.db.QueryRowContext(ctx, `SELECT open FROM shop WHERE id = 1`).Scan(&open)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	return open, err
}

func (s *stockStore) setOpen(ctx context.Context, open bool) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO shop (id, open) VALUES (1, ?) ON CONFLICT (id) DO UPDATE SET open = excluded.open`, open)
	return err
}

func (s *checkoutServer) handleShop(w http.ResponseWriter, r *http.Request) {
	open, err := s.stock.isOpen(r.Context())
	if err != nil {
		log.Printf("read shop state: %v", err)
		writeError(w, http.StatusInternalServerError, "État de la boutique indisponible.")
		return
	}
	writeJSON(w, http.StatusOK, shopState{Open: &open})
}

func (s *checkoutServer) handleSetShop(w http.ResponseWriter, r *http.Request) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "Le format JSON est requis.")
		return
	}

	var state shopState
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&state); err != nil || state.Open == nil {
		writeError(w, http.StatusBadRequest, "La requête est invalide.")
		return
	}

	if err := s.stock.setOpen(r.Context(), *state.Open); err != nil {
		log.Printf("set shop state: %v", err)
		writeError(w, http.StatusInternalServerError, "Modification impossible.")
		return
	}
	if s.onShopChange != nil {
		go s.onShopChange()
	}
	writeJSON(w, http.StatusOK, state)
}
