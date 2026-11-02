package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestProbeSizes exercises the bounded concurrent size probes against a
// local server: successes carry the size, failures stay -1.
func TestProbeSizes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok.iso":
			w.Header().Set("Content-Length", "1000")
		case "/gone.iso":
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	urls := []string{srv.URL + "/ok.iso", srv.URL + "/gone.iso", srv.URL + "/teapot.iso"}
	sizes := probeSizes(ctx, urls)
	if sizes[urls[0]] != 1000 {
		t.Errorf("ok size = %d, want 1000", sizes[urls[0]])
	}
	if sizes[urls[1]] != -1 {
		t.Errorf("gone size = %d, want -1", sizes[urls[1]])
	}
	if sizes[urls[2]] != -1 {
		t.Errorf("teapot size = %d, want -1", sizes[urls[2]])
	}
}
