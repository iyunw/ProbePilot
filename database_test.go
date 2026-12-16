package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClickHouseStates(t *testing.T) {
	for _, value := range []string{"0", "1", "2"} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "POST" {
				t.Error("method")
			}
			b, _ := io.ReadAll(r.Body)
			if strings.Contains(string(b), "system.settings") {
				w.Write([]byte(value))
			} else {
				w.Write([]byte("1"))
			}
		}))
		expected := "readonly"
		want := "ok"
		if value == "0" {
			want = "clickhouse expected readonly actual writable"
		}
		if got := clickhouseProbe(context.Background(), Target{Address: s.URL, Mode: "readonly", Expected: expected}); got != want {
			t.Fatal(value, got)
		}
		s.Close()
	}
}
func TestClickHouseCleanupFailure(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		q := string(b)
		switch {
		case strings.Contains(q, "system.settings"):
			w.Write([]byte("0"))
		case strings.HasPrefix(q, "DROP"):
			w.WriteHeader(403)
		case strings.HasPrefix(q, "SELECT value FROM probepilot"):
			w.Write([]byte("mismatch"))
		}
	}))
	defer s.Close()
	if got := clickhouseProbe(context.Background(), Target{Address: s.URL, Mode: "readwrite"}); got != "clickhouse cleanup" {
		t.Fatal(got)
	}
}
