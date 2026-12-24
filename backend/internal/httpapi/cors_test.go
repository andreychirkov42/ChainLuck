package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCORSChecksOriginAndPreflight(t *testing.T) {
	for _, item := range []struct {
		origin, method, requested string
		code                      int
		allowed                   bool
	}{
		{"http://localhost:5173", "GET", "", 204, true},
		{"https://other.test", "GET", "", 403, false},
		{"http://localhost:5173", "OPTIONS", "GET", 204, true},
		{"http://localhost:5173", "OPTIONS", "POST", 405, false},
		{"", "GET", "", 204, false},
	} {
		called := false
		handler := WithCORS(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { called = true; w.WriteHeader(204) }), "http://localhost:5173")
		r := httptest.NewRequest(item.method, "/api/health", nil)
		if item.origin != "" {
			r.Header.Set("Origin", item.origin)
		}
		if item.requested != "" {
			r.Header.Set("Access-Control-Request-Method", item.requested)
		}
		out := httptest.NewRecorder()
		handler.ServeHTTP(out, r)
		if out.Code != item.code || (out.Header().Get("Access-Control-Allow-Origin") != "") != item.allowed {
			t.Fatalf("code=%d headers=%v", out.Code, out.Header())
		}
		if item.method == "OPTIONS" && called {
			t.Fatal("preflight reached application")
		}
	}
}

func TestCORSRejectsUnexpectedHeadersAndDoesNotEnableCredentials(t *testing.T) {
	handler := WithCORS(http.NotFoundHandler(), "http://localhost:5173")
	r := httptest.NewRequest("OPTIONS", "/api/bets", nil)
	r.Header.Set("Origin", "http://localhost:5173")
	r.Header.Set("Access-Control-Request-Method", "GET")
	r.Header.Set("Access-Control-Request-Headers", "Authorization")
	out := httptest.NewRecorder()
	handler.ServeHTTP(out, r)
	if out.Code != 403 || out.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Fatalf("code=%d", out.Code)
	}
	out = httptest.NewRecorder()
	WithCORS(http.NotFoundHandler(), "").ServeHTTP(out, httptest.NewRequest("GET", "/api/bets", nil))
	if out.Code != 404 || out.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("disabled CORS changed handler")
	}
}
