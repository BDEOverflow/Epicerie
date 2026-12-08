package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

const onlineRedBulls = `{"name":"Camille Martin","room":"B204","payment_method":"online","items":[{"product_id":"red-bull","quantity":2}]}`

func startOnlineOrder(t *testing.T, notifier *testNotifier) (*checkoutServer, string) {
	t.Helper()
	provider := &testPaymentProvider{paymentURL: "https://pay.example/checkout"}
	server := &checkoutServer{stock: newTestStore(t, 3), paymentProvider: provider, notifier: notifier, publicURL: "https://shop.example"}
	if code := sendCheckout(t, server, onlineRedBulls).Code; code != http.StatusOK {
		t.Fatalf("checkout = %d, want 200", code)
	}
	returnURL, err := url.Parse(provider.request.RedirectURL)
	if err != nil || returnURL.Host != "shop.example" || returnURL.Query().Get("commande") == "" {
		t.Fatalf("redirect URL = %q", provider.request.RedirectURL)
	}
	return server, returnURL.Query().Get("commande")
}

func confirm(server *checkoutServer, token string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/api/checkout/confirm", strings.NewReader(`{"token":"`+token+`"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.handleConfirm(response, request)
	return response
}

func TestOnlineOrderIsSentOnlyOnReturnAndOnlyOnce(t *testing.T) {
	notifier := &testNotifier{}
	server, token := startOnlineOrder(t, notifier)

	if len(notifier.orders) != 0 {
		t.Fatal("nothing must be sent before the buyer returns")
	}
	assertLevel(t, server.stock, "red-bull", 1)

	response := confirm(server, token)
	var result confirmedOrder
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil || result.Room != "B204" {
		t.Fatalf("response = %d %+v %v", response.Code, result, err)
	}
	if code := confirm(server, token).Code; code != http.StatusNotFound {
		t.Fatalf("second confirm = %d, want 404", code)
	}
	if len(notifier.orders) != 1 {
		t.Fatalf("notifications = %d, want 1", len(notifier.orders))
	}
	assertLevel(t, server.stock, "red-bull", 1)
}

func TestPaidOrderSurvivesANotificationFailure(t *testing.T) {
	notifier := &testNotifier{err: errors.New("down")}
	server, token := startOnlineOrder(t, notifier)

	if code := confirm(server, token).Code; code != http.StatusBadGateway {
		t.Fatalf("confirm = %d, want 502", code)
	}
	assertLevel(t, server.stock, "red-bull", 1)
	notifier.err = nil
	if code := confirm(server, token).Code; code != http.StatusOK {
		t.Fatalf("retry = %d, want 200", code)
	}
}

func TestUnpaidOrderExpiresAndReleasesStock(t *testing.T) {
	server, token := startOnlineOrder(t, &testNotifier{})

	if err := server.stock.releaseExpired(context.Background(), time.Now().Add(holdDuration+time.Minute)); err != nil {
		t.Fatal(err)
	}
	assertLevel(t, server.stock, "red-bull", 3)
	if code := confirm(server, token).Code; code != http.StatusNotFound {
		t.Fatalf("confirm after expiry = %d, want 404", code)
	}
}
