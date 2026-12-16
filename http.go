package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

type HTTPConfig struct {
	Method, Body, Check, Statuses, Contains string
	Headers                                 map[string]string
}

func validHTTP(c HTTPConfig) bool {
	if c.Method != "" && !strings.Contains("|GET|HEAD|POST|PUT|PATCH|DELETE|OPTIONS|", "|"+c.Method+"|") {
		return false
	}
	if c.Check != "" && c.Check != "status" && c.Check != "content" && c.Check != "both" {
		return false
	}
	if (c.Check == "content" || c.Check == "both") && (c.Contains == "" || c.Method == "HEAD") {
		return false
	}
	if c.Statuses != "" {
		for _, v := range strings.Split(c.Statuses, ",") {
			n, e := strconv.Atoi(strings.TrimSpace(v))
			if e != nil || n < 100 || n > 599 {
				return false
			}
		}
	}
	for k, v := range c.Headers {
		if strings.ContainsAny(k+v, "\r\n") {
			return false
		}
	}
	return true
}
func httpProbe(ctx context.Context, t Target) string {
	c := t.HTTP
	if !validHTTP(c) {
		return "http config"
	}
	method := c.Method
	if method == "" {
		method = "GET"
	}
	req, e := http.NewRequestWithContext(ctx, method, t.Address, strings.NewReader(c.Body))
	if e != nil {
		return "http config"
	}
	for k, v := range c.Headers {
		req.Header.Set(k, v)
	}
	res, e := (&http.Client{CheckRedirect: client.CheckRedirect}).Do(req)
	if e != nil {
		return "http request"
	}
	defer res.Body.Close()
	if c.Check != "content" {
		ok := res.StatusCode >= 200 && res.StatusCode < 300
		if c.Statuses != "" {
			ok = false
			for _, v := range strings.Split(c.Statuses, ",") {
				if strings.TrimSpace(v) == strconv.Itoa(res.StatusCode) {
					ok = true
				}
			}
		}
		if !ok {
			return fmt.Sprintf("http status %d", res.StatusCode)
		}
	}
	if c.Check == "content" || c.Check == "both" {
		b, e := io.ReadAll(io.LimitReader(res.Body, 1048577))
		if e != nil {
			return "http body read"
		}
		if len(b) > 1048576 {
			return "http body too large"
		}
		if !strings.Contains(string(b), c.Contains) {
			return "http content mismatch"
		}
	}
	return "ok"
}
