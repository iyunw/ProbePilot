package main

import (
	"context"
	"net/url"
	"os"
	"testing"
)

func TestPGExpected(t *testing.T) {
	a := os.Getenv("TEST_DB")
	if a == "" {
		t.Skip()
	}
	ctx := context.Background()
	if got := probe(ctx, "pg", Target{Kind: "pg", Address: a, Mode: "readonly", Expected: "readonly"}); got != "pg expected readonly actual writable" {
		t.Fatal(got)
	}
	if got := probe(ctx, "pg", Target{Kind: "pg", Address: a, Mode: "readonly", Expected: "writable"}); got != "ok" {
		t.Fatal(got)
	}
	u, _ := url.Parse(a)
	q := u.Query()
	q.Set("options", "-c default_transaction_read_only=on")
	u.RawQuery = q.Encode()
	if got := probe(ctx, "pg", Target{Kind: "pg", Address: u.String(), Mode: "readonly", Expected: "readonly"}); got != "ok" {
		t.Fatal(got)
	}
	if got := probe(ctx, "pg", Target{Kind: "pg", Address: u.String(), Mode: "readonly", Expected: "writable"}); got != "pg expected writable actual readonly" {
		t.Fatal(got)
	}
}
