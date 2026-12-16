package main

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestDatabaseServices(t *testing.T) {
	for _, kind := range []string{"pg", "redis", "mysql", "clickhouse", "mongodb"} {
		t.Run(kind, func(t *testing.T) {
			address := os.Getenv("ACCEPTANCE_" + map[string]string{"pg": "PG", "redis": "REDIS", "mysql": "MYSQL", "clickhouse": "CLICKHOUSE", "mongodb": "MONGODB"}[kind])
			if address == "" {
				t.Skip("real service not configured")
			}
			for _, mode := range []string{"readonly", "readwrite"} {
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				got := probe(ctx, kind, Target{Kind: kind, Address: address, Mode: mode, Expected: "writable"})
				cancel()
				if got != "ok" {
					t.Fatalf("%s %s: %s", kind, mode, got)
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if got := probe(ctx, kind, Target{Kind: kind, Address: address, Mode: "readonly", Expected: "readonly"}); got != kind+" expected readonly actual writable" {
				t.Fatalf("unexpected readonly validation %s", got)
			}
		})
	}
}
