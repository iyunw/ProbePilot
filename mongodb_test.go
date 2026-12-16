package main

import (
	"context"
	"testing"
)

func TestMongoStates(t *testing.T) {
	cases := []struct {
		expected string
		w, r, s  bool
		want     string
	}{
		{"readonly", true, false, false, "mongodb expected readonly actual writable"},
		{"writable", false, false, true, "mongodb expected writable actual readonly"},
		{"readonly", false, false, true, ""}, {"writable", true, false, false, ""},
		{"", false, false, false, "mongodb state unavailable"},
		{"readonly", true, true, false, ""},
	}
	for _, c := range cases {
		if got := mongoState(c.expected, c.w, c.r, c.s); got != c.want {
			t.Fatalf("%+v: %s", c, got)
		}
	}
	if got := mongoProbe(context.Background(), Target{Address: "http://invalid/db"}); got != "mongodb config" {
		t.Fatal(got)
	}
	if got := mongoProbe(context.Background(), Target{Address: "mongodb://localhost"}); got != "mongodb database required" {
		t.Fatal(got)
	}
}
