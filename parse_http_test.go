package main

import (
	"context"
	"net"
	"net/http"
	"strings"
	"testing"
)

// TestHTTPGetErrorIsEnglish is the regression for: httpGet returned a
// hardcoded Chinese "返回" in the error string, which leaked into the UI
// even in English mode. The error text must stay ASCII.
func TestHTTPGetErrorIsEnglish(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/forbidden", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusForbidden)
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	defer srv.Close()

	_, err = httpGet(context.Background(), "http://"+ln.Addr().String()+"/forbidden")
	if err == nil {
		t.Fatal("expected error for 403 response")
	}
	msg := err.Error()
	if strings.Contains(msg, "返回") {
		t.Fatalf("error string still contains Chinese: %q", msg)
	}
	if !strings.Contains(msg, "returned") {
		t.Fatalf("error string should use English 'returned', got %q", msg)
	}
}
