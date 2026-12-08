package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClosedShopRefusesOrders(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"
	server := &checkoutServer{stock: newTestStore(t, 3)}
	mux := http.NewServeMux()
	server.registerAdmin(mux, token)

	setShop := func(authorization, body string) int {
		request := httptest.NewRequest(http.MethodPost, "/api/admin/shop", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", authorization)
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response.Code
	}
	valid := "Bearer " + token

	if code := setShop("", `{"open":false}`); code != http.StatusUnauthorized {
		t.Fatalf("anonymous toggle = %d, want 401", code)
	}
	if code := setShop(valid, `{}`); code != http.StatusBadRequest {
		t.Fatalf("missing value = %d, want 400", code)
	}

	if code := setShop(valid, `{"open":false}`); code != http.StatusOK {
		t.Fatalf("close = %d, want 200", code)
	}
	if code := sendCheckout(t, server, twoRedBulls).Code; code != http.StatusServiceUnavailable {
		t.Fatalf("order while closed = %d, want 503", code)
	}
	assertLevel(t, server.stock, "red-bull", 3)

	if code := setShop(valid, `{"open":true}`); code != http.StatusOK {
		t.Fatalf("reopen = %d, want 200", code)
	}
	if code := sendCheckout(t, server, twoRedBulls).Code; code != http.StatusOK {
		t.Fatalf("order once reopened = %d, want 200", code)
	}
}
