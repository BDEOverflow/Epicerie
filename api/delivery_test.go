package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdminAddsDeliveryPeople(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"
	server := &checkoutServer{stock: newTestStore(t, 20)}
	mux := http.NewServeMux()
	server.registerAdmin(mux, token)
	mux.HandleFunc("GET /api/delivery-people", server.handleDeliveryNames)

	send := func(method, path, authorization, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", authorization)
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}
	save := func(authorization, body string) int {
		return send(http.MethodPost, "/api/admin/delivery-people", authorization, body).Code
	}
	valid := "Bearer " + token
	nina := `{"name":"Nina","discord_id":"123456789012345678"}`
	order := `{"name":"Camille Martin","room":"B204","payment_method":"cash","delivery_person":"Nina","items":[{"product_id":"red-bull","quantity":1}]}`

	if code := sendCheckout(t, server, order).Code; code != http.StatusBadRequest {
		t.Fatalf("order before adding = %d, want 400", code)
	}
	if code := save("Bearer wrong", nina); code != http.StatusUnauthorized {
		t.Fatalf("unauthorized save = %d, want 401", code)
	}
	for _, body := range []string{`{"name":"Nina","discord_id":""}`, `{"name":"Nina","discord_id":"<@1>"}`, `{"name":"@everyone","discord_id":"123456789012345678"}`} {
		if code := save(valid, body); code != http.StatusBadRequest {
			t.Fatalf("save %s = %d, want 400", body, code)
		}
	}
	if code := save(valid, nina); code != http.StatusOK {
		t.Fatalf("save = %d, want 200", code)
	}
	if code := sendCheckout(t, server, order).Code; code != http.StatusOK {
		t.Fatalf("order after adding = %d, want 200", code)
	}

	names := send(http.MethodGet, "/api/delivery-people", "", "").Body.String()
	for _, want := range []string{`"Nina"`, `"Jules"`} {
		if !strings.Contains(names, want) {
			t.Fatalf("names = %s, want %s", names, want)
		}
	}
	if strings.Contains(names, "123456789012345678") {
		t.Fatalf("public list leaks Discord IDs: %s", names)
	}
}
