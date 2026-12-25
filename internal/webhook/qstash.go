package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Tickets never carry update payloads or Telegram credentials.
type Ticket struct {
	ID         string `json:"id"`
	Generation int64  `json:"generation"`
	Bot        int64  `json:"bot"`
	Epoch      string `json:"epoch"`
}
type Scheduler interface {
	Publish(context.Context, Ticket, time.Time) error
}
type QStash struct {
	Token, Destination, Current, Next string
	Client                            *http.Client
}

func (q QStash) Publish(ctx context.Context, t Ticket, at time.Time) error {
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", "https://qstash.upstash.io/v2/publish/"+q.Destination, bytes.NewReader(data))
	if err != nil {
		return errors.New("invalid queue address")
	}
	req.Header.Set("Authorization", "Bearer "+q.Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Upstash-Not-Before", strconv.FormatInt(at.Add(time.Second-1).Unix(), 10))
	req.Header.Set("Upstash-Retries", "3")
	// A terminated invocation cannot release its claim. Give the durable
	// claim time to expire before QStash redelivers that same ticket.
	req.Header.Set("Upstash-Retry-Delay", strconv.FormatInt((lease+5*time.Second).Milliseconds(), 10))
	req.Header.Set("Upstash-Timeout", "55s")
	req.Header.Set("Upstash-Deduplication-Id", fmt.Sprintf("%x", sha256.Sum256(data)))
	res, err := q.Client.Do(req)
	if err != nil {
		return errors.New("queue transport")
	}
	defer res.Body.Close()
	if res.StatusCode == 429 || res.StatusCode == 402 || res.StatusCode == 412 {
		slog.Warn("Scheduler quota or limit reached", "code", res.StatusCode)
	}
	var out struct {
		MessageID    string `json:"messageId"`
		Deduplicated bool
	}
	if res.StatusCode/100 != 2 || json.NewDecoder(io.LimitReader(res.Body, 8192)).Decode(&out) != nil || out.MessageID == "" && !out.Deduplicated {
		return errors.New("unconfirmed publication")
	}
	return nil
}
func (q QStash) Verify(token string, raw []byte, dest string, now time.Time) bool {
	parts := strings.Split(token, ".")
	if len(token) > 8192 || len(parts) != 3 {
		return false
	}
	decode := base64.RawURLEncoding.DecodeString
	sig, err := decode(parts[2])
	if err != nil {
		return false
	}
	ok := false
	for _, key := range []string{q.Current, q.Next} {
		if key == "" {
			continue
		}
		mac := hmac.New(sha256.New, []byte(key))
		mac.Write([]byte(parts[0] + "." + parts[1]))
		ok = hmac.Equal(mac.Sum(nil), sig) || ok
	}
	if !ok {
		return false
	}
	var header struct{ Alg string }
	var claims struct {
		Iss, Sub, Body string
		Exp, Nbf       int64
	}
	h, e1 := decode(parts[0])
	p, e2 := decode(parts[1])
	if e1 != nil || e2 != nil || json.Unmarshal(h, &header) != nil || header.Alg != "HS256" || json.Unmarshal(p, &claims) != nil {
		return false
	}
	digest := sha256.Sum256(raw)
	return claims.Iss == "Upstash" && claims.Sub == dest && claims.Nbf > 0 && claims.Nbf <= now.Unix() && claims.Exp > now.Unix() && hmac.Equal([]byte(strings.TrimRight(claims.Body, "=")), []byte(base64.RawURLEncoding.EncodeToString(digest[:])))
}
