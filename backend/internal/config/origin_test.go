package config

import "testing"

func TestFrontendOriginAcceptsOnlySingleOrigin(t *testing.T) {
	for _, value := range []string{"", "http://localhost:5173", "https://example.test", "http://127.0.0.1:8081"} {
		t.Setenv("FRONTEND_ORIGIN", value)
		if got, err := LoadFrontendOrigin(); err != nil || got != value {
			t.Fatalf("origin=%q err=%v", got, err)
		}
	}
	for _, value := range []string{"*", "null", "http://user:pass@localhost:5173", "http://localhost:5173/", "https://example.test/path", "https://example.test?token=x", "https://example.test#x", "example.test", "http://localhost:0", "http://localhost:70000", " http://localhost:5173"} {
		t.Setenv("FRONTEND_ORIGIN", value)
		if _, err := LoadFrontendOrigin(); err == nil {
			t.Fatalf("accepted %q", value)
		}
	}
}
