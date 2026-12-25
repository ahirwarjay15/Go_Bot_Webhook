package webhook

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"github.com/ahirwarjay15/bot-go/internal/config"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func signed(body []byte, url, key string, now time.Time) string {
	enc := base64.RawURLEncoding.EncodeToString
	digest := sha256.Sum256(body)
	raw, _ := json.Marshal(map[string]any{"body": enc(digest[:]), "iss": "Upstash", "sub": url, "nbf": now.Unix(), "exp": now.Unix() + 60})
	data := enc([]byte(`{"alg":"HS256"}`)) + "." + enc(raw)
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(data))
	return data + "." + enc(mac.Sum(nil))
}
func request(a *App, route, method string, raw []byte, secret string) int {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, "/api/"+route, bytes.NewReader(raw))
	req.Header.Set("X-Telegram-Bot-Api-Secret-Token", secret)
	req.Header.Set("Upstash-Signature", secret)
	req.Header.Set("Authorization", "Bearer "+secret)
	a.Serve(rec, req, route)
	return rec.Code
}
func TestHTTPBoundaries(t *testing.T) {
	a := &App{Now: time.Now, Secret: "dummy", Admin: "private"}
	for _, x := range []struct {
		route, method, body, secret string
		code                        int
	}{
		{"telegram", "POST", "{}", "", 401}, {"telegram", "GET", "", "dummy", 405}, {"telegram", "POST", "{}", "dummy", 400}, {"telegram", "POST", "{", "dummy", 400}, {"telegram", "POST", strings.Repeat("x", 1<<20+1), "dummy", 413}, {"task", "POST", "{}", "invalid", 401}, {"daily", "POST", "{}", "invalid", 401}, {"health", "GET", "", "", 200}, {"ready", "GET", "", "", 401}, {"recover", "POST", "", "", 401},
	} {
		if c := request(a, x.route, x.method, []byte(x.body), x.secret); c != x.code {
			t.Fatal(x.route, c)
		}
	}
}
func TestSignatureRotation(t *testing.T) {
	now := time.Unix(100, 0)
	q := QStash{Current: "one", Next: "two"}
	b := []byte("test")
	for _, key := range []string{q.Current, q.Next} {
		jwt := signed(b, "dest", key, now)
		if !q.Verify(jwt, b, "dest", now) || q.Verify(jwt, b, "other", now) || q.Verify(jwt, []byte("changed"), "dest", now) || q.Verify(jwt, b, "dest", now.Add(time.Minute)) || q.Verify(jwt, b, "dest", now.Add(-time.Second)) {
			t.Fatal("signature validation")
		}
	}
}

type fakeTransport func(*http.Request) (*http.Response, error)

func (f fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestQStashPublishWire(t *testing.T) {
	var key string
	status := 200
	q := QStash{Destination: "https://fixture.invalid/api/task", Token: "dummy"}
	q.Client = &http.Client{Transport: fakeTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "POST" || r.URL.Path != "/v2/publish/"+q.Destination || r.Header.Get("Authorization") != "Bearer dummy" || r.Header.Get("Upstash-Not-Before") != "101" || r.Header.Get("Upstash-Retries") != "3" || r.Header.Get("Upstash-Retry-Delay") != "95000" {
			t.Fatal("publication headers")
		}
		current := r.Header.Get("Upstash-Deduplication-Id")
		if current == "" || key != "" && key != current {
			t.Fatal("unstable publication ID")
		}
		key = current
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"messageId":"fixture"}`))}, nil
	})}
	ticket := Ticket{"test", 5, 101, "epoch"}
	if err := q.Publish(t.Context(), ticket, time.Unix(100, 1)); err != nil {
		t.Fatal(err)
	}
	status = 429
	if err := q.Publish(t.Context(), ticket, time.Unix(100, 1)); err == nil {
		t.Fatal("quota swallowed")
	}
}

func TestStrictEnvelope(t *testing.T) {
	for _, raw := range []string{
		`{"update_id":1,"update_id":2,"message":{"chat":{"id":5},"message_id":8}}`,
		`{"update_id":1,"chat_member":{"date":1,"chat":{"id":-1},"new_chat_member":{"status":"member","user":{"id":2}}}}`,
		`{"update_id":1,"callback_query":{"data":"x","from":{"id":3}}}`,
		`{"update_id":1,"message":{"chat":{"id":5},"message_id":8}}{}`,
	} {
		if _, _, err := decodeUpdate([]byte(raw)); err == nil {
			t.Fatal("invalid update accepted")
		}
	}
}

func TestDuplicateAuthenticationHeaders(t *testing.T) {
	a := &App{Secret: "fixture", Now: time.Now}
	for route, header := range map[string]string{"telegram": "X-Telegram-Bot-Api-Secret-Token", "task": "Upstash-Signature"} {
		req := httptest.NewRequest(http.MethodPost, "/api/"+route, strings.NewReader("{}"))
		req.Header.Add(header, "fixture")
		req.Header.Add(header, "other")
		rec := httptest.NewRecorder()
		a.Serve(rec, req, route)
		if rec.Code != http.StatusUnauthorized {
			t.Fatal(route, rec.Code)
		}
	}
}

func TestDeploymentConfiguration(t *testing.T) {
	channel := int64(-101)
	cfg := &config.Settings{BotToken: "101:" + strings.Repeat("z", 32), SourceChannelID: &channel}
	env := map[string]string{
		"BOT_ENV": "test", "VERCEL_ENV": "", "PUBLIC_ORIGIN": "https://fixture.invalid",
		"MAINTENANCE_SECRET": strings.Repeat("a", 32), "TELEGRAM_WEBHOOK_SECRET": strings.Repeat("b", 32),
		"WEBHOOK_EPOCH": strings.Repeat("c", 32), "QSTASH_TOKEN": "fixture", "QSTASH_CURRENT_SIGNING_KEY": "one", "QSTASH_NEXT_SIGNING_KEY": "two", "ALLOW_PRODUCTION_ADMIN": "",
	}
	for k, v := range env {
		t.Setenv(k, v)
	}
	app, err := configuredApp(cfg)
	if err != nil || app.ID != 101 {
		t.Fatal("test configuration rejected")
	}
	for k, v := range map[string]string{"VERCEL_ENV": "preview", "PUBLIC_ORIGIN": "http://fixture.invalid", "BOT_ENV": "production", "WEBHOOK_EPOCH": env["MAINTENANCE_SECRET"], "QSTASH_TOKEN": ""} {
		t.Setenv(k, v)
		if _, err := configuredApp(cfg); err == nil {
			t.Fatal("accepted", k)
		}
		t.Setenv(k, env[k])
	}
	channel = 101
	if _, err := configuredApp(cfg); err == nil {
		t.Fatal("accepted private user as storage")
	}
}
