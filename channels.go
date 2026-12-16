package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Channel struct {
	Name, Type, URL, Secret, Token, ChatID string
	Enabled                                bool
}

func validChannel(c Channel) bool {
	if c.Type == "telegram" {
		return c.Token != "" && c.ChatID != "" && !strings.ContainsAny(c.Token, "/\r\n")
	}
	if c.Type != "webhook" && c.Type != "feishu" && c.Type != "dingtalk" && c.Type != "wecom" {
		return false
	}
	u, e := url.Parse(c.URL)
	return e == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https")
}
func channelRequest(c Channel, text string) (string, map[string]any) {
	endpoint := c.URL
	body := map[string]any{"text": text}
	switch c.Type {
	case "feishu":
		body = map[string]any{"msg_type": "text", "content": map[string]string{"text": text}}
		if c.Secret != "" {
			ts := strconv.FormatInt(time.Now().Unix(), 10)
			mac := hmac.New(sha256.New, []byte(ts+"\n"+c.Secret))
			body["timestamp"] = ts
			body["sign"] = base64.StdEncoding.EncodeToString(mac.Sum(nil))
		}
	case "dingtalk", "wecom":
		body = map[string]any{"msgtype": "text", "text": map[string]string{"content": text}}
		if c.Type == "dingtalk" && c.Secret != "" {
			ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
			mac := hmac.New(sha256.New, []byte(c.Secret))
			mac.Write([]byte(ts + "\n" + c.Secret))
			u, _ := url.Parse(endpoint)
			q := u.Query()
			q.Set("timestamp", ts)
			q.Set("sign", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
			u.RawQuery = q.Encode()
			endpoint = u.String()
		}
	case "telegram":
		endpoint = "https://api.telegram.org/bot" + c.Token + "/sendMessage"
		body = map[string]any{"chat_id": c.ChatID, "text": text}
	}
	return endpoint, body
}
func sendChannel(c Channel, text string) error {
	endpoint, body := channelRequest(c, text)
	b, _ := json.Marshal(body)
	req, e := http.NewRequest("POST", endpoint, bytes.NewReader(b))
	if e != nil {
		return fmt.Errorf("invalid request")
	}
	req.Header.Set("Content-Type", "application/json")
	res, e := client.Do(req)
	if e != nil {
		return fmt.Errorf("network error")
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	if c.Type == "webhook" {
		return nil
	}
	raw, e := io.ReadAll(io.LimitReader(res.Body, 65536))
	if e != nil {
		return fmt.Errorf("response error")
	}
	var v map[string]json.RawMessage
	if json.Unmarshal(raw, &v) != nil {
		return fmt.Errorf("invalid response")
	}
	if c.Type == "telegram" {
		var ok bool
		if json.Unmarshal(v["ok"], &ok) != nil || !ok {
			return fmt.Errorf("Telegram rejected message")
		}
		return nil
	}
	key := "errcode"
	if c.Type == "feishu" {
		key = "code"
		if _, ok := v[key]; !ok {
			key = "StatusCode"
		}
	}
	var code int
	if json.Unmarshal(v[key], &code) != nil || code != 0 {
		return fmt.Errorf("platform rejected message")
	}
	return nil
}
func testChannel(w http.ResponseWriter, r *http.Request) {
	var c Channel
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&c) != nil || !validChannel(c) {
		http.Error(w, "invalid channel", 400)
		return
	}

	e := sendChannel(c, "ProbePilot 测试通知：通知渠道连接成功")
	destination, _ := json.Marshal(c)
	status := "sent"
	failure := ""
	if e != nil {
		status = "failed"
		failure = e.Error()
	}
	if db != nil {
		db.Exec("insert into alert_events(kind,node,target,message,webhook,status,attempts,last_attempt,last_error,delivery_history) values('test','','','ProbePilot 测试通知',$1,$2,1,now(),$3,jsonb_build_array(jsonb_build_object('Time',now(),'Success',$2='sent','Error',$3::text)))", string(destination), status, failure)
	}
	if e != nil {
		http.Error(w, failure, 502)
		return
	}

	w.WriteHeader(204)
}
