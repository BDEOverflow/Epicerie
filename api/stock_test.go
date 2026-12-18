package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
)

func newTestStore(t *testing.T, quantity int) *stockStore {
	t.Helper()
	store, err := openStockStore(filepath.Join(t.TempDir(), "stock.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.db.Close() })

	if quantity > 0 {
		var items []checkoutItem
		for id := range catalog {
			items = append(items, checkoutItem{ProductID: id, Quantity: quantity})
		}
		if err := store.move(context.Background(), items, "manual", ""); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

func assertLevel(t *testing.T, store *stockStore, id string, want int) {
	t.Helper()
	levels, err := store.levels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if levels[id] != want {
		t.Fatalf("%s level = %d, want %d", id, levels[id], want)
	}
}

const twoRedBulls = `{"name":"Camille Martin","room":"B204","payment_method":"cash","items":[{"product_id":"red-bull","quantity":2}]}`

func TestCheckoutTakesStock(t *testing.T) {
	server := &checkoutServer{stock: newTestStore(t, 3)}

	if code := sendCheckout(t, server, twoRedBulls).Code; code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	assertLevel(t, server.stock, "red-bull", 1)

	if code := sendCheckout(t, server, twoRedBulls).Code; code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", code)
	}
	assertLevel(t, server.stock, "red-bull", 1)
}

func TestRefusedOrderTakesNothing(t *testing.T) {
	store := newTestStore(t, 3)
	err := store.move(context.Background(), []checkoutItem{{"m-and-ms", -1}, {"red-bull", -4}}, "sale", "ref")
	if !errors.Is(err, errInsufficientStock) {
		t.Fatalf("error = %v, want insufficient stock", err)
	}
	assertLevel(t, store, "m-and-ms", 3)
}

func TestFailedPaymentLinkReleasesStock(t *testing.T) {
	server := &checkoutServer{
		stock:           newTestStore(t, 3),
		paymentProvider: &testPaymentProvider{paymentURL: "http://pay.example/checkout"},
	}
	body := `{"name":"Camille Martin","room":"B204","payment_method":"online","items":[{"product_id":"red-bull","quantity":2}]}`

	if code := sendCheckout(t, server, body).Code; code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", code)
	}
	assertLevel(t, server.stock, "red-bull", 3)
}

func TestConcurrentBuyersCannotOversell(t *testing.T) {
	store := newTestStore(t, 5)
	var buyers sync.WaitGroup
	var mu sync.Mutex
	sold := 0
	for range 20 {
		buyers.Go(func() {
			err := store.move(context.Background(), []checkoutItem{{"red-bull", -1}}, "sale", "ref")
			if err == nil {
				mu.Lock()
				sold++
				mu.Unlock()
			} else if !errors.Is(err, errInsufficientStock) {
				t.Error(err)
			}
		})
	}
	buyers.Wait()

	if sold != 5 {
		t.Fatalf("sold = %d, want 5", sold)
	}
	assertLevel(t, store, "red-bull", 0)
}

func TestStockCommandAndEndpoint(t *testing.T) {
	store := newTestStore(t, 0)
	if err := runStockCommand(context.Background(), store, []string{"stock", "add", "m-and-ms", "12", "m-and-ms", "-2"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := runStockCommand(context.Background(), store, []string{"stock", "add", "nope", "1"}, io.Discard); err == nil {
		t.Fatal("unknown product must be rejected")
	}

	response := httptest.NewRecorder()
	(&checkoutServer{stock: store}).handleStock(response, httptest.NewRequest(http.MethodGet, "/api/stock", nil))
	var levels map[string]int
	if err := json.NewDecoder(response.Body).Decode(&levels); err != nil {
		t.Fatal(err)
	}
	if levels["m-and-ms"] != 10 || len(levels) != len(catalog) {
		t.Fatalf("levels = %v", levels)
	}
}
