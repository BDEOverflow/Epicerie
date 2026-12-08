package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type testNotifier struct {
	err    error
	orders []checkoutRequest
}

func (n *testNotifier) NotifyOrder(_ context.Context, order checkoutRequest, _ int) error {
	n.orders = append(n.orders, order)
	return n.err
}

func TestDiscordNotifierSendsOrderWithoutPings(t *testing.T) {
	var payload struct {
		Content         string `json:"content"`
		AllowedMentions struct {
			Parse []string `json:"parse"`
		} `json:"allowed_mentions"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	notifier := &discordNotifier{webhookURL: server.URL, client: server.Client()}
	order := checkoutRequest{Name: "Camille", Room: "@everyone`", PaymentMethod: "cash", Items: []checkoutItem{{"red-bull", 3}}}
	if err := notifier.NotifyOrder(context.Background(), order, 450); err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"`Camille`", "`@everyone'`", "- 3 x Red Bull\n", "4,50 €"} {
		if !strings.Contains(payload.Content, want) {
			t.Errorf("message misses %q:\n%s", want, payload.Content)
		}
	}
	if payload.AllowedMentions.Parse == nil || len(payload.AllowedMentions.Parse) != 0 {
		t.Errorf("mentions must be disabled, got %v", payload.AllowedMentions.Parse)
	}
}

func TestDiscordErrorsNeverLeakTheWebhookURL(t *testing.T) {
	notifier := &discordNotifier{webhookURL: "http://127.0.0.1:1/secret-token", client: &http.Client{}}
	err := notifier.NotifyOrder(context.Background(), checkoutRequest{}, 0)
	if err == nil || strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("error = %v", err)
	}
}

func TestOrderIsRefusedWhenNotificationFails(t *testing.T) {
	notifier := &testNotifier{err: errors.New("down")}
	server := &checkoutServer{stock: newTestStore(t, 3), notifier: notifier}

	if code := sendCheckout(t, server, twoRedBulls).Code; code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", code)
	}
	assertLevel(t, server.stock, "red-bull", 3)

	notifier.err = nil
	if code := sendCheckout(t, server, twoRedBulls).Code; code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	assertLevel(t, server.stock, "red-bull", 1)
}
