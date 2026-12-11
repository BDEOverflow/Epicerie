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

func startOnlineOrder(t *testing.T, notifier *testNotifier) (*checkoutServer, string, *testPaymentProvider) {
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
	if provider.request.WebhookURL != "https://shop.example/api/sumup/webhook" {
		t.Fatalf("webhook URL = %q", provider.request.WebhookURL)
	}
	return server, returnURL.Query().Get("commande"), provider
}

func webhook(server *checkoutServer, checkoutID string) int {
	body := `{"event_type":"CHECKOUT_STATUS_CHANGED","id":"` + checkoutID + `"}`
	response := httptest.NewRecorder()
	server.handleSumUpWebhook(response, httptest.NewRequest(http.MethodPost, "/api/sumup/webhook", strings.NewReader(body)))
	return response.Code
}

func confirm(server *checkoutServer, token string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/api/checkout/confirm", strings.NewReader(`{"token":"`+token+`"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.handleConfirm(response, request)
	return response
}

func TestUnpaidOrderIsNeverSent(t *testing.T) {
	notifier := &testNotifier{}
	server, token, _ := startOnlineOrder(t, notifier)

	if code := confirm(server, token).Code; code != http.StatusPaymentRequired {
		t.Fatalf("confirm = %d, want 402", code)
	}
	if code := webhook(server, "checkout-1"); code != http.StatusNoContent {
		t.Fatalf("webhook = %d, want 204", code)
	}
	if len(notifier.orders) != 0 {
		t.Fatal("an unpaid order was sent")
	}
}

func TestPaidOrderIsSentOnceByWebhookAndReturn(t *testing.T) {
	notifier := &testNotifier{}
	server, token, provider := startOnlineOrder(t, notifier)
	provider.paid = true

	if code := webhook(server, "checkout-1"); code != http.StatusNoContent {
		t.Fatalf("webhook = %d, want 204", code)
	}
	response := confirm(server, token)
	var result confirmedOrder
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil || result.Room != "B204" {
		t.Fatalf("response = %d %+v %v", response.Code, result, err)
	}
	webhook(server, "checkout-1")
	if code := webhook(server, "unknown"); code != http.StatusNoContent {
		t.Fatalf("unknown checkout = %d, want 204", code)
	}
	if len(notifier.orders) != 1 {
		t.Fatalf("notifications = %d, want 1", len(notifier.orders))
	}

	if err := server.stock.releaseExpired(context.Background(), time.Now().Add(holdDuration+time.Minute)); err != nil {
		t.Fatal(err)
	}
	assertLevel(t, server.stock, "red-bull", 1)
}

func TestFailedNotificationAsksSumUpToRetry(t *testing.T) {
	notifier := &testNotifier{err: errors.New("down")}
	server, _, provider := startOnlineOrder(t, notifier)
	provider.paid = true

	if code := webhook(server, "checkout-1"); code != http.StatusBadGateway {
		t.Fatalf("webhook = %d, want 502", code)
	}
	assertLevel(t, server.stock, "red-bull", 1)
	notifier.err = nil
	if code := webhook(server, "checkout-1"); code != http.StatusNoContent {
		t.Fatalf("retry = %d, want 204", code)
	}
	if len(notifier.orders) != 2 {
		t.Fatalf("attempts = %d, want 2", len(notifier.orders))
	}
}

func TestUnpaidOrderExpiresAndReleasesStock(t *testing.T) {
	server, token, _ := startOnlineOrder(t, &testNotifier{})

	if err := server.stock.releaseExpired(context.Background(), time.Now().Add(holdDuration+time.Minute)); err != nil {
		t.Fatal(err)
	}
	assertLevel(t, server.stock, "red-bull", 3)
	if code := confirm(server, token).Code; code != http.StatusNotFound {
		t.Fatalf("confirm after expiry = %d, want 404", code)
	}
}

func TestRefusingOnlineOrderRefundsTheBuyerOnce(t *testing.T) {
	notifier := &testNotifier{}
	server, token, provider := startOnlineOrder(t, notifier)
	provider.paid = true
	if code := webhook(server, "checkout-1"); code != http.StatusNoContent {
		t.Fatalf("webhook = %d, want 204", code)
	}

	if err := server.RefundOrder(context.Background(), token); err != nil {
		t.Fatal(err)
	}
	if len(provider.refunds) != 1 || provider.refunds[0] != "checkout-1" {
		t.Fatalf("refunds = %v, want checkout-1 once", provider.refunds)
	}
	if err := server.RefundOrder(context.Background(), token); err != nil {
		t.Fatal(err)
	}
	if len(provider.refunds) != 1 {
		t.Fatalf("refunds = %v, want a single refund for a repeated refusal", provider.refunds)
	}
}

func TestRefundFailureCanBeRetried(t *testing.T) {
	server, token, provider := startOnlineOrder(t, &testNotifier{})
	provider.paid = true
	provider.refundErr = errors.New("SumUp down")
	if code := webhook(server, "checkout-1"); code != http.StatusNoContent {
		t.Fatalf("webhook = %d, want 204", code)
	}

	if err := server.RefundOrder(context.Background(), token); err == nil {
		t.Fatal("want the refund to fail")
	}
	provider.refundErr = nil
	if err := server.RefundOrder(context.Background(), token); err != nil {
		t.Fatal(err)
	}
	if len(provider.refunds) != 1 {
		t.Fatalf("refunds = %v, want one retry to succeed", provider.refunds)
	}
}

func TestCashOrderHasNothingToRefund(t *testing.T) {
	server := &checkoutServer{stock: newTestStore(t, 3), paymentProvider: &testPaymentProvider{}}

	if err := server.RefundOrder(context.Background(), "never-held"); !errors.Is(err, errUnknownOrder) {
		t.Fatalf("err = %v, want errUnknownOrder", err)
	}
}
