package main

import (
	"context"
	"github.com/jackc/pgx/v5"
	"net/url"
	"os"
	"testing"
)

func TestPGReadOnly(t *testing.T) {
	address := os.Getenv("TEST_DB")
	if address == "" {
		t.Skip("TEST_DB required")
	}
	ctx := context.Background()
	c, e := pgx.Connect(ctx, address)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close(ctx)
	for _, mode := range []string{"readonly", "readwrite"} {
		if got := probe(ctx, "pg", Target{Kind: "pg", Address: address, Mode: mode}); got != "ok" {
			t.Fatalf("%s: %s", mode, got)
		}
	}
	u, e := url.Parse(address)
	if e != nil {
		t.Fatal(e)
	}
	q := u.Query()
	q.Set("options", "-c default_transaction_read_only=on")
	u.RawQuery = q.Encode()
	if got := probe(ctx, "pg", Target{Kind: "pg", Address: u.String(), Mode: "readwrite"}); got != "pg readonly" {
		t.Fatal(got)
	}
	if got := probe(ctx, "pg", Target{Kind: "pg", Address: u.String(), Mode: "readonly"}); got != "ok" {
		t.Fatal(got)
	}
	_, e = c.Exec(ctx, "create role probepilot_test_reader login; grant connect on database postgres to probepilot_test_reader; grant usage on schema public to probepilot_test_reader; grant select on public.probepilot_probe_check to probepilot_test_reader")
	if e != nil {
		t.Fatal(e)
	}
	defer c.Exec(ctx, "drop owned by probepilot_test_reader; drop role probepilot_test_reader")
	u.User = url.User("probepilot_test_reader")
	q.Del("options")
	u.RawQuery = q.Encode()
	if got := probe(ctx, "pg", Target{Kind: "pg", Address: u.String(), Mode: "readwrite"}); got != "pg write" {
		t.Fatal(got)
	}
	var n int
	if e = c.QueryRow(ctx, "select count(*) from public.probepilot_probe_check").Scan(&n); e != nil || n != 0 {
		t.Fatalf("cleanup %d %v", n, e)
	}
}
