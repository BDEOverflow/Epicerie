package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"

	_ "modernc.org/sqlite"
)

const stockSchema = `
CREATE TABLE IF NOT EXISTS stock_movements (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	product_id TEXT    NOT NULL,
	delta      INTEGER NOT NULL CHECK (delta <> 0),
	reason     TEXT    NOT NULL CHECK (reason IN ('sale', 'release', 'manual')),
	order_ref  TEXT    NOT NULL DEFAULT '',
	created_at TEXT    NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS stock_movements_product ON stock_movements (product_id);
CREATE TABLE IF NOT EXISTS held_orders (
	token      TEXT    PRIMARY KEY,
	payload    TEXT    NOT NULL,
	expires_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS shop (
	id   INTEGER PRIMARY KEY CHECK (id = 1),
	open INTEGER NOT NULL CHECK (open IN (0, 1))
);`

var errInsufficientStock = errors.New("insufficient stock")

type stockStore struct {
	db *sql.DB
}

func openStockStore(path string) (*stockStore, error) {
	// immediate transactions lock before reading, so two buyers cannot both take the last item
	dsn := "file:" + (&url.URL{Path: path}).EscapedPath() +
		"?_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open stock database: %w", err)
	}
	if _, err := db.Exec(stockSchema); err != nil {
		db.Close()
		return nil, fmt.Errorf("prepare stock database %q: %w", path, err)
	}
	return &stockStore{db: db}, nil
}

// move records one movement per item, all or nothing, and never lets a level drop below zero.
func (s *stockStore) move(ctx context.Context, items []checkoutItem, reason, orderRef string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, item := range items {
		var level int
		row := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(delta), 0) FROM stock_movements WHERE product_id = ?`, item.ProductID)
		if err := row.Scan(&level); err != nil {
			return err
		}
		if level+item.Quantity < 0 {
			return fmt.Errorf("%w: %s has %d left", errInsufficientStock, item.ProductID, level)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO stock_movements (product_id, delta, reason, order_ref) VALUES (?, ?, ?, ?)`,
			item.ProductID, item.Quantity, reason, orderRef,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *stockStore) levels(ctx context.Context) (map[string]int, error) {
	levels := make(map[string]int, len(catalog))
	for id := range catalog {
		levels[id] = 0
	}

	rows, err := s.db.QueryContext(ctx, `SELECT product_id, SUM(delta) FROM stock_movements GROUP BY product_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var id string
		var level int
		if err := rows.Scan(&id, &level); err != nil {
			return nil, err
		}
		if _, known := catalog[id]; known {
			levels[id] = level
		}
	}
	return levels, rows.Err()
}

func negated(items []checkoutItem) []checkoutItem {
	result := make([]checkoutItem, len(items))
	for i, item := range items {
		result[i] = checkoutItem{ProductID: item.ProductID, Quantity: -item.Quantity}
	}
	return result
}
