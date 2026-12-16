package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChannels(t *testing.T) {
	for _, kind := range []string{"webhook", "feishu", "dingtalk", "wecom"} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var b map[string]any
			json.NewDecoder(r.Body).Decode(&b)
			if kind == "feishu" {
				if b["msg_type"] != "text" || b["sign"] == nil || b["timestamp"] == nil {
					t.Error("feishu payload")
				}
			} else if kind != "webhook" {
				if b["msgtype"] != "text" {
					t.Error(kind)
				}
				if kind == "dingtalk" && r.URL.Query().Get("sign") == "" {
					t.Error("signature")
				}
			}
			json.NewEncoder(w).Encode(map[string]int{"code": 0, "errcode": 0})
		}))
		if e := sendChannel(Channel{Type: kind, URL: s.URL, Secret: "secret"}, "test"); e != nil {
			t.Fatal(kind, e)
		}
		s.Close()
	}
	endpoint, b := channelRequest(Channel{Type: "telegram", Token: "token", ChatID: "-123"}, "hello")
	if !strings.HasSuffix(endpoint, "/bottoken/sendMessage") || b["chat_id"] != "-123" || b["text"] != "hello" {
		t.Fatal(endpoint, b)
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]int{"errcode": 400})
	}))
	defer s.Close()
	if sendChannel(Channel{Type: "wecom", URL: s.URL}, "test") == nil {
		t.Fatal("platform error ignored")
	}
}
