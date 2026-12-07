package helperpanel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckHelperPanel(t *testing.T) {
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		switch r.URL.Path {
		case "/":
			w.WriteHeader(http.StatusOK)
		case "/redirect":
			http.Redirect(w, r, "/", http.StatusFound)
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer service.Close()

	ctx := context.Background()
	if err := checkHelperPanel(ctx, service.URL); err != nil {
		t.Fatalf("ready panel rejected: %v", err)
	}
	for _, path := range []string{"/redirect", "/unavailable"} {
		if err := checkHelperPanel(ctx, service.URL+path); err == nil {
			t.Errorf("%s was treated as a ready panel", path)
		}
	}
	service.Close()
	if err := checkHelperPanel(ctx, service.URL); err == nil {
		t.Error("stopped panel was treated as ready")
	}
}
