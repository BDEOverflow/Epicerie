package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheckoutUsesCatalogPrices(t *testing.T) {
	server := &checkoutServer{stock: newTestStore(t, 20)}
	request := `{"name":"Camille Martin","room":"B204","payment_method":"cash","items":[{"product_id":"red-bull","quantity":2},{"product_id":"madeleine","quantity":1}]}`
	response := sendCheckout(t, server, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", response.Code, http.StatusOK, response.Body)
	}
	var result checkoutResponse
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.TotalCents != 400 {
		t.Fatalf("total = %d, want 400 cents", result.TotalCents)
	}
	if result.Status != "accepted" {
		t.Fatalf("status = %q, want accepted", result.Status)
	}
}

func TestCheckoutAcceptsUpdatedMenuProducts(t *testing.T) {
	total, err := calculateTotal([]checkoutItem{
		{ProductID: "oasis-pomme-cassis-framboise", Quantity: 1},
		{ProductID: "red-bull-ice", Quantity: 1},
		{ProductID: "red-bull-juneberry", Quantity: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	if total != 400 {
		t.Fatalf("total = %d, want 400 cents", total)
	}
}

func TestCheckoutRejectsUnknownProductsAndInvalidQuantities(t *testing.T) {
	tests := []struct {
		name string
		item string
	}{
		{name: "unknown product", item: `{"product_id":"unknown","quantity":1}`},
		{name: "zero quantity", item: `{"product_id":"red-bull","quantity":0}`},
		{name: "quantity over limit", item: `{"product_id":"red-bull","quantity":21}`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := &checkoutServer{stock: newTestStore(t, 20)}
			body := `{"name":"Camille Martin","room":"B204","payment_method":"cash","items":[` + test.item + `]}`
			response := sendCheckout(t, server, body)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
			}
		})
	}
}

func TestCheckoutRejectsDuplicateLines(t *testing.T) {
	server := &checkoutServer{stock: newTestStore(t, 20)}
	body := `{"name":"Camille Martin","room":"B204","payment_method":"cash","items":[{"product_id":"red-bull","quantity":1},{"product_id":"red-bull","quantity":1}]}`
	response := sendCheckout(t, server, body)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestOnlineCheckoutRequiresPaymentProvider(t *testing.T) {
	server := &checkoutServer{stock: newTestStore(t, 20)}
	body := `{"name":"Camille Martin","room":"B204","payment_method":"online","items":[{"product_id":"red-bull","quantity":1}]}`
	response := sendCheckout(t, server, body)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusServiceUnavailable)
	}
}

func TestOnlineCheckoutPassesOnlyAmountToPaymentProvider(t *testing.T) {
	provider := &testPaymentProvider{paymentURL: "https://pay.example/checkout"}
	server := &checkoutServer{stock: newTestStore(t, 20), paymentProvider: provider}
	body := `{"name":"Camille Martin","room":"B204","payment_method":"online","items":[{"product_id":"red-bull","quantity":2}]}`
	response := sendCheckout(t, server, body)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", response.Code, http.StatusOK, response.Body)
	}
	if provider.request.AmountCents != 300 || provider.request.Currency != "EUR" {
		t.Fatalf("provider request = %+v, want 300 EUR cents", provider.request)
	}
	if strings.Contains(response.Body.String(), "Camille") || strings.Contains(response.Body.String(), "B204") {
		t.Fatal("checkout response must not expose customer details")
	}
}

func TestOnlineCheckoutRejectsNonHTTPSPaymentURL(t *testing.T) {
	server := &checkoutServer{
		stock:           newTestStore(t, 20),
		paymentProvider: &testPaymentProvider{paymentURL: "http://pay.example/checkout"},
	}
	body := `{"name":"Camille Martin","room":"B204","payment_method":"online","items":[{"product_id":"red-bull","quantity":1}]}`
	response := sendCheckout(t, server, body)
	if response.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadGateway)
	}
}

func TestCheckoutRejectsUnexpectedJSONFields(t *testing.T) {
	server := &checkoutServer{stock: newTestStore(t, 20)}
	body := `{"name":"Camille Martin","room":"B204","payment_method":"cash","items":[{"product_id":"red-bull","quantity":1}],"total_cents":1}`
	response := sendCheckout(t, server, body)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestCheckoutRejectsControlCharactersInName(t *testing.T) {
	server := &checkoutServer{stock: newTestStore(t, 20)}
	body := `{"name":"Camille\nMartin","room":"B204","payment_method":"cash","items":[{"product_id":"red-bull","quantity":1}]}`
	response := sendCheckout(t, server, body)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestCheckoutAddsDeliveryPersonSupplement(t *testing.T) {
	server := &checkoutServer{stock: newTestStore(t, 20)}
	body := `{"name":"Camille Martin","room":"B204","payment_method":"cash","delivery_person":"Jules","items":[{"product_id":"red-bull","quantity":1}]}`
	response := sendCheckout(t, server, body)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", response.Code, http.StatusOK, response.Body)
	}
	var result checkoutResponse
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.TotalCents != 200 {
		t.Fatalf("total = %d, want 200 cents (150 item + 50 delivery person supplement)", result.TotalCents)
	}
}

func TestCheckoutRejectsUnknownDeliveryPerson(t *testing.T) {
	tests := []string{
		"Robert",                    // not on the list
		"Jules; DROP TABLE orders;", // attempted injection
		"Jules\n@everyone",          // attempted Discord mention/formatting break-out
	}

	for _, deliveryPerson := range tests {
		t.Run(deliveryPerson, func(t *testing.T) {
			server := &checkoutServer{stock: newTestStore(t, 20)}
			body, err := json.Marshal(map[string]any{
				"name": "Camille Martin", "room": "B204", "payment_method": "cash", "delivery_person": deliveryPerson,
				"items": []map[string]any{{"product_id": "red-bull", "quantity": 1}},
			})
			if err != nil {
				t.Fatal(err)
			}
			response := sendCheckout(t, server, string(body))
			if response.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
			}
		})
	}
}

func TestCheckoutOmittedDeliveryPersonAddsNoSupplement(t *testing.T) {
	server := &checkoutServer{stock: newTestStore(t, 20)}
	body := `{"name":"Camille Martin","room":"B204","payment_method":"cash","items":[{"product_id":"red-bull","quantity":1}]}`
	response := sendCheckout(t, server, body)

	var result checkoutResponse
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.TotalCents != 150 {
		t.Fatalf("total = %d, want 150 cents (no delivery person supplement)", result.TotalCents)
	}
}

func sendCheckout(t *testing.T, server *checkoutServer, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/api/checkout", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.handleCheckout(response, request)
	return response
}

type testPaymentProvider struct {
	paymentURL string
	request    paymentLinkRequest
	paid       bool
	refunds    []string
	refundErr  error
}

func (p *testPaymentProvider) CreatePaymentLink(_ context.Context, request paymentLinkRequest) (paymentLink, error) {
	p.request = request
	return paymentLink{ID: "checkout-1", URL: p.paymentURL}, nil
}

func (p *testPaymentProvider) IsPaid(_ context.Context, checkoutID string) (bool, error) {
	return p.paid && checkoutID == "checkout-1", nil
}

func (p *testPaymentProvider) RefundPayment(_ context.Context, checkoutID string) error {
	if p.refundErr != nil {
		return p.refundErr
	}
	p.refunds = append(p.refunds, checkoutID)
	return nil
}
