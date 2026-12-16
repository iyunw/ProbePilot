package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPAssertions(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.Method != "POST" || string(b) != "ping" || r.Header.Get("X-Probe") != "yes" {
			t.Error("request")
		}
		w.WriteHeader(201)
		w.Write([]byte("healthy"))
	}))
	defer s.Close()
	target := Target{Kind: "http", Address: s.URL, HTTP: HTTPConfig{Method: "POST", Body: "ping", Headers: map[string]string{"X-Probe": "yes"}, Check: "both", Statuses: "201", Contains: "healthy"}}
	if got := httpProbe(context.Background(), target); got != "ok" {
		t.Fatal(got)
	}
	target.HTTP.Contains = "failed"
	if got := httpProbe(context.Background(), target); got != "http content mismatch" {
		t.Fatal(got)
	}
	target.HTTP.Contains = "healthy"
	target.HTTP.Statuses = "200"
	if got := httpProbe(context.Background(), target); got != "http status 201" {
		t.Fatal(got)
	}
	target.HTTP.Check = "content"
	if got := httpProbe(context.Background(), target); got != "ok" {
		t.Fatal(got)
	}
	target.HTTP.Method = "HEAD"
	if validHTTP(target.HTTP) {
		t.Fatal("HEAD content accepted")
	}
}
