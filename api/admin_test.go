package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdminStock(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"
	store := newTestStore(t, 0)
	server := &checkoutServer{stock: store}
	mux := http.NewServeMux()
	server.registerAdmin(mux, token)

	send := func(method, authorization, body string) int {
		request := httptest.NewRequest(method, "/api/admin/stock", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", authorization)
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response.Code
	}
	add := `{"product_id":"m-and-ms","quantity":5}`
	valid := "Bearer " + token

	for _, authorization := range []string{"", token, "Bearer wrong"} {
		if code := send(http.MethodGet, authorization, ""); code != http.StatusUnauthorized {
			t.Fatalf("GET with %q = %d, want 401", authorization, code)
		}
		if code := send(http.MethodPost, authorization, add); code != http.StatusUnauthorized {
			t.Fatalf("POST with %q = %d, want 401", authorization, code)
		}
	}
	assertLevel(t, store, "m-and-ms", 0)

	for _, test := range []struct {
		body string
		want int
	}{
		{add, http.StatusOK},
		{`{"product_id":"m-and-ms","quantity":-6}`, http.StatusConflict},
		{`{"product_id":"nope","quantity":1}`, http.StatusBadRequest},
		{`{"product_id":"m-and-ms","quantity":0}`, http.StatusBadRequest},
		{`{"product_id":"m-and-ms","quantity":1001}`, http.StatusBadRequest},
	} {
		if code := send(http.MethodPost, valid, test.body); code != test.want {
			t.Fatalf("POST %s = %d, want %d", test.body, code, test.want)
		}
	}
	assertLevel(t, store, "m-and-ms", 5)

	disabled := http.NewServeMux()
	server.registerAdmin(disabled, "")
	response := httptest.NewRecorder()
	disabled.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/admin/stock", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("disabled admin = %d, want 404", response.Code)
	}
}
