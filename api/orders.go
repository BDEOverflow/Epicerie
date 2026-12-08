package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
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
}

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
	_, err = s.db.ExecContext(ctx, `INSERT INTO held_orders (token, payload, expires_at) VALUES (?, ?, ?)`, token, payload, expiresAt.Unix())
	return err
}

// claimOrder removes the order while reading it, so it can only be sent once
func (s *stockStore) claimOrder(ctx context.Context, token string) (heldOrder, error) {
	var held heldOrder
	var payload []byte
	if err := s.db.QueryRowContext(ctx, `DELETE FROM held_orders WHERE token = ? RETURNING payload`, token).Scan(&payload); err != nil {
		return held, err
	}
	return held, json.Unmarshal(payload, &held)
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

// the return from SumUp is trusted as proof of payment, nothing is checked with SumUp
func (s *checkoutServer) handleConfirm(w http.ResponseWriter, r *http.Request) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "Le format JSON est requis.")
		return
	}
	var request struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&request); err != nil || request.Token == "" {
		writeError(w, http.StatusBadRequest, "La requête est invalide.")
		return
	}

	s.releaseExpired(r.Context())
	held, err := s.stock.claimOrder(r.Context(), request.Token)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Commande déjà transmise ou expirée. Si tu as payé sans être livré, contacte le BDE.")
		return
	}
	if err != nil {
		log.Printf("claim order %s: %v", request.Token, err)
		writeError(w, http.StatusInternalServerError, "Impossible de confirmer la commande. Recharge la page.")
		return
	}

	if s.notifier != nil {
		if err := s.notifier.NotifyOrder(context.WithoutCancel(r.Context()), held.Order, held.TotalCents); err != nil {
			log.Printf("notify order %s: %v", request.Token, err)
			// the buyer has paid: keep the order for a retry
			if err := s.stock.holdOrder(context.WithoutCancel(r.Context()), request.Token, held, time.Now().Add(24*time.Hour)); err != nil {
				log.Printf("keep order %s: %v", request.Token, err)
			}
			writeError(w, http.StatusBadGateway, "La commande n’a pas pu être transmise au BDE. Recharge la page.")
			return
		}
	}
	writeJSON(w, http.StatusOK, confirmedOrder{Name: held.Order.Name, Room: held.Order.Room})
}
