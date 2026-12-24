package config

import "testing"

func TestHTTPAddress(t *testing.T) {
	for _, item := range []struct{ value, want string }{
		{"", "127.0.0.1:8080"}, {"127.0.0.1:8081", "127.0.0.1:8081"}, {":8080", ":8080"}, {"[::1]:8080", "[::1]:8080"},
	} {
		t.Setenv("HTTP_ADDR", item.value)
		if got, err := LoadHTTPAddress(); err != nil || got != item.want {
			t.Fatalf("address=%s err=%v", got, err)
		}
	}
	for _, value := range []string{"8080", "http://localhost:8080", "127.0.0.1:0", "127.0.0.1:65536", "localhost:abc", " localhost:8080", "localhost:8080\n"} {
		t.Setenv("HTTP_ADDR", value)
		if _, err := LoadHTTPAddress(); err == nil {
			t.Fatalf("accepted %q", value)
		}
	}
}
