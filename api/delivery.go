package main

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"mime"
	"net/http"
	"os"
	"strings"
	"unicode/utf8"
)

// the first delivery people, copied into an empty table; DELIVERY_PEOPLE_FILE overrides it
//
//go:embed delivery_people.json
var defaultDeliveryPeople []byte

type deliveryPerson struct {
	Name      string `json:"name"`
	DiscordID string `json:"discord_id"`
}

func validDeliveryName(name string) bool {
	length := utf8.RuneCountInString(name)
	return length >= 2 && length <= 40 && validName(name)
}

func isDiscordSnowflake(id string) bool {
	if len(id) < 17 || len(id) > 20 {
		return false
	}
	for _, digit := range id {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

func (s *stockStore) seedDeliveryPeople(ctx context.Context) error {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM delivery_people`).Scan(&count); err != nil || count > 0 {
		return err
	}

	data := defaultDeliveryPeople
	if path := strings.TrimSpace(os.Getenv("DELIVERY_PEOPLE_FILE")); path != "" {
		var err error
		if data, err = os.ReadFile(path); err != nil {
			return fmt.Errorf("read delivery people: %w", err)
		}
	}
	var people map[string]string
	if err := json.Unmarshal(data, &people); err != nil {
		return fmt.Errorf("parse delivery people: %w", err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for name, id := range people {
		if !validDeliveryName(name) || (id != "" && !isDiscordSnowflake(id)) {
			return fmt.Errorf("delivery people: invalid name or Discord user ID for %q", name)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO delivery_people (name, discord_id) VALUES (?, ?)`, name, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// saving an existing name replaces its ID, which is how a typo gets fixed
func (s *stockStore) saveDeliveryPerson(ctx context.Context, person deliveryPerson) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO delivery_people (name, discord_id) VALUES (?, ?)
		ON CONFLICT (name) DO UPDATE SET discord_id = excluded.discord_id`,
		person.Name, person.DiscordID)
	return err
}

func (s *stockStore) deliveryPerson(ctx context.Context, name string) (deliveryPerson, bool, error) {
	person := deliveryPerson{Name: name}
	err := s.db.QueryRowContext(ctx, `SELECT discord_id FROM delivery_people WHERE name = ?`, name).Scan(&person.DiscordID)
	if errors.Is(err, sql.ErrNoRows) {
		return person, false, nil
	}
	return person, err == nil, err
}

func (s *stockStore) deliveryPeople(ctx context.Context) ([]deliveryPerson, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name, discord_id FROM delivery_people ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	people := []deliveryPerson{}
	for rows.Next() {
		var person deliveryPerson
		if err := rows.Scan(&person.Name, &person.DiscordID); err != nil {
			return nil, err
		}
		people = append(people, person)
	}
	return people, rows.Err()
}

// buyers only get the names: Discord IDs stay behind the admin token
func (s *checkoutServer) handleDeliveryNames(w http.ResponseWriter, r *http.Request) {
	people, err := s.stock.deliveryPeople(r.Context())
	if err != nil {
		log.Printf("read delivery people: %v", err)
		writeError(w, http.StatusInternalServerError, "Livreurs indisponibles.")
		return
	}
	names := make([]string, len(people))
	for i, person := range people {
		names[i] = person.Name
	}
	writeJSON(w, http.StatusOK, names)
}

func (s *checkoutServer) handleDeliveryPeople(w http.ResponseWriter, r *http.Request) {
	people, err := s.stock.deliveryPeople(r.Context())
	if err != nil {
		log.Printf("read delivery people: %v", err)
		writeError(w, http.StatusInternalServerError, "Livreurs indisponibles.")
		return
	}
	writeJSON(w, http.StatusOK, people)
}

func (s *checkoutServer) handleSaveDeliveryPerson(w http.ResponseWriter, r *http.Request) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "Le format JSON est requis.")
		return
	}

	var person deliveryPerson
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&person); err != nil {
		writeError(w, http.StatusBadRequest, "La requête est invalide.")
		return
	}
	person.Name = strings.TrimSpace(person.Name)
	person.DiscordID = strings.TrimSpace(person.DiscordID)
	if !validDeliveryName(person.Name) {
		writeError(w, http.StatusBadRequest, "Nom invalide (2 à 40 caractères).")
		return
	}
	if !isDiscordSnowflake(person.DiscordID) {
		writeError(w, http.StatusBadRequest, "ID Discord invalide (17 à 20 chiffres).")
		return
	}

	if err := s.stock.saveDeliveryPerson(r.Context(), person); err != nil {
		log.Printf("save delivery person: %v", err)
		writeError(w, http.StatusInternalServerError, "Modification impossible.")
		return
	}
	s.handleDeliveryPeople(w, r)
}
