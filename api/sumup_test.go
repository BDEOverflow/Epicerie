package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSumUpProviderCreatesHostedCheckout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %q, want POST", r.Method)
		}
		if r.Header.Get("Authorization") != "Bearer test-api-key" {
			t.Errorf("authorization header = %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("content type = %q", r.Header.Get("Content-Type"))
		}

		requestBody, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request: %v", err)
			return
		}
		var payload sumUpCreateCheckoutRequest
		if err := json.Unmarshal(requestBody, &payload); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		if payload.CheckoutReference == "" || len(payload.CheckoutReference) > 64 {
			t.Errorf("checkout reference = %q", payload.CheckoutReference)
		}
		if payload.Amount != 12 || payload.Currency != "EUR" {
			t.Errorf("amount/currency = %v %q, want 12 EUR", payload.Amount, payload.Currency)
		}
		if payload.MerchantCode != "MC123456" || !payload.HostedCheckout.Enabled {
			t.Errorf("merchant/hosted checkout = %q %v", payload.MerchantCode, payload.HostedCheckout.Enabled)
		}
		if payload.Description != "Commande snacks et boissons" {
			t.Errorf("description = %q", payload.Description)
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"checkout-1","hosted_checkout_url":"https://checkout.sumup.com/pay/test-checkout"}`))
	}))
	defer server.Close()

	provider := &sumUpProvider{
		apiKey:       "test-api-key",
		merchantCode: "MC123456",
		client:       server.Client(),
		endpoint:     server.URL,
	}
	paymentURL, err := provider.CreatePaymentLink(context.Background(), paymentLinkRequest{
		AmountCents: 1200,
		Currency:    "EUR",
		Description: "Commande snacks et boissons",
	})
	if err != nil {
		t.Fatal(err)
	}
	if paymentURL.URL != "https://checkout.sumup.com/pay/test-checkout" || paymentURL.ID != "checkout-1" {
		t.Fatalf("payment URL = %q", paymentURL)
	}
}

func TestSumUpProviderRejectsInvalidHostedCheckoutURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"hosted_checkout_url":"https://malicious.example/pay"}`))
	}))
	defer server.Close()

	provider := &sumUpProvider{
		apiKey:       "test-api-key",
		merchantCode: "MC123456",
		client:       server.Client(),
		endpoint:     server.URL,
	}
	if _, err := provider.CreatePaymentLink(context.Background(), paymentLinkRequest{
		AmountCents: 100,
		Currency:    "EUR",
	}); err == nil {
		t.Fatal("expected invalid hosted checkout URL to fail")
	}
}

func TestSumUpProviderRejectsFailedAPIResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
	}))
	defer server.Close()

	provider := &sumUpProvider{
		apiKey:       "test-api-key",
		merchantCode: "MC123456",
		client:       server.Client(),
		endpoint:     server.URL,
	}
	if _, err := provider.CreatePaymentLink(context.Background(), paymentLinkRequest{
		AmountCents: 100,
		Currency:    "EUR",
	}); err == nil {
		t.Fatal("expected non-201 SumUp response to fail")
	}
}

func TestSumUpProviderConfiguration(t *testing.T) {
	tests := []struct {
		name        string
		apiKey      string
		merchant    string
		wantEnabled bool
		wantError   bool
	}{
		{name: "unconfigured", wantEnabled: false},
		{name: "API key missing", merchant: "MC123456", wantError: true},
		{name: "merchant code missing", apiKey: "test-api-key", wantError: true},
		{name: "configured", apiKey: "test-api-key", merchant: "MC123456", wantEnabled: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("SUMUP_API_KEY", test.apiKey)
			t.Setenv("SUMUP_MERCHANT_CODE", test.merchant)

			provider, err := newSumUpProviderFromEnv()
			if (err != nil) != test.wantError {
				t.Fatalf("error = %v, wantError %v", err, test.wantError)
			}
			if (provider != nil) != test.wantEnabled {
				t.Fatalf("provider configured = %v, want %v", provider != nil, test.wantEnabled)
			}
		})
	}
}

func TestSumUpProviderOnlyTrustsPaidStatus(t *testing.T) {
	status := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/checkout-1" || r.Header.Get("Authorization") != "Bearer key" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"status":"` + status + `"}`))
	}))
	defer server.Close()
	provider := &sumUpProvider{apiKey: "key", client: server.Client(), endpoint: server.URL}

	for _, test := range []struct {
		status string
		paid   bool
	}{{"PENDING", false}, {"FAILED", false}, {"EXPIRED", false}, {"PAID", true}} {
		status = test.status
		paid, err := provider.IsPaid(context.Background(), "checkout-1")
		if err != nil || paid != test.paid {
			t.Fatalf("%s: paid = %v, %v", test.status, paid, err)
		}
	}
}

func TestSumUpProviderRefundsThePaidTransaction(t *testing.T) {
	var refundedTransaction string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer key" {
			t.Errorf("authorization header = %q", r.Header.Get("Authorization"))
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/checkout-1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"transactions":[{"id":"tx-failed","status":"FAILED"},{"id":"tx-paid","status":"SUCCESSFUL"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/merchants/merchant/payments/tx-paid/refunds":
			if body, _ := io.ReadAll(r.Body); string(body) != "{}" {
				t.Errorf("refund body = %q, want an empty object for a full refund", body)
			}
			refundedTransaction = "tx-paid"
			w.WriteHeader(http.StatusCreated)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	provider := &sumUpProvider{
		apiKey:         "key",
		merchantCode:   "merchant",
		client:         server.Client(),
		endpoint:       server.URL,
		refundEndpoint: server.URL + "/merchants/",
	}
	if err := provider.RefundPayment(context.Background(), "checkout-1"); err != nil {
		t.Fatal(err)
	}
	if refundedTransaction != "tx-paid" {
		t.Fatalf("refunded transaction = %q, want the successful one", refundedTransaction)
	}
}

func TestSumUpProviderReportsWhyARefundFailed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"transactions":[{"id":"tx-paid","status":"SUCCESSFUL"}]}`))
			return
		}
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"detail":"not refundable"}`))
	}))
	defer server.Close()

	provider := &sumUpProvider{apiKey: "key", merchantCode: "merchant", client: server.Client(), endpoint: server.URL, refundEndpoint: server.URL + "/merchants/"}
	err := provider.RefundPayment(context.Background(), "checkout-1")
	if err == nil || !strings.Contains(err.Error(), "409") || !strings.Contains(err.Error(), "not refundable") {
		t.Fatalf("error = %v, want the status and SumUp's reason", err)
	}
}

func TestSumUpProviderRejectsCheckoutWithoutPaidTransaction(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"transactions":[]}`))
	}))
	defer server.Close()

	provider := &sumUpProvider{apiKey: "key", client: server.Client(), endpoint: server.URL, refundEndpoint: server.URL + "/refund/"}
	if err := provider.RefundPayment(context.Background(), "checkout-1"); err == nil {
		t.Fatal("expected a checkout without transactions to fail")
	}
}
