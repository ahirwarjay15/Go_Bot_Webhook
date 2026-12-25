package webhook

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/ahirwarjay15/bot-go/internal/config"
	"github.com/ahirwarjay15/bot-go/internal/database"
	"github.com/ahirwarjay15/bot-go/internal/services"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type App struct {
	ID                         int64
	Epoch, Base, Secret, Admin string
	Config                     *config.Settings
	Queue                      Scheduler
	Signer                     QStash
	Now                        func() time.Time
	DB                         *mongo.Database
	Client                     *gotgbot.BaseBotClient
	mu                         sync.Mutex
}

var runtimeApp *App
var initialize sync.Once

func FromEnv() (*App, error) {
	cfg, err := config.GetSettings()
	if err != nil {
		return nil, errors.New("invalid bot settings")
	}
	return configuredApp(cfg)
}
func configuredApp(cfg *config.Settings) (*App, error) {
	prefix, secret, _ := strings.Cut(cfg.BotToken, ":")
	id, err := strconv.ParseInt(prefix, 10, 64)
	base := os.Getenv("PUBLIC_ORIGIN")
	u, e := url.Parse(base)
	epoch := os.Getenv("WEBHOOK_EPOCH")
	auth := os.Getenv("TELEGRAM_WEBHOOK_SECRET")
	admin := os.Getenv("MAINTENANCE_SECRET")
	env := os.Getenv("BOT_ENV")
	queue := QStash{Token: os.Getenv("QSTASH_TOKEN"), Current: os.Getenv("QSTASH_CURRENT_SIGNING_KEY"), Next: os.Getenv("QSTASH_NEXT_SIGNING_KEY"), Destination: base + "/api/task", Client: &http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	valid := regexp.MustCompile("^[A-Za-z0-9_-]{32,256}$")
	if cfg.SourceChannelID == nil || *cfg.SourceChannelID >= 0 || auth == epoch || admin == epoch || err != nil || id <= 0 || !regexp.MustCompile("^[a-zA-Z0-9_-]{20,}$").MatchString(secret) || !valid.MatchString(auth) || !valid.MatchString(admin) || admin == auth || !valid.MatchString(epoch) || queue.Token == "" || queue.Current == "" || queue.Next == "" || e != nil || u.Scheme != "https" || u.Hostname() == "" || base != "https://"+u.Host || u.User != nil || (env != "test" && env != "production") || os.Getenv("VERCEL_ENV") == "preview" || (env == "production" && os.Getenv("VERCEL_ENV") != "production" && os.Getenv("ALLOW_PRODUCTION_ADMIN") != "yes") {
		return nil, errors.New("invalid webhook configuration")
	}
	tg := services.NewNoPreviewBotClient().BaseBotClient
	tg.Client.Timeout = 7 * time.Second
	tg.Client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &App{ID: id, Epoch: epoch, Base: base, Secret: auth, Admin: admin, Config: cfg, Queue: queue, Signer: queue, Now: time.Now, Client: tg}, nil
}
func Handle(w http.ResponseWriter, r *http.Request, route string) {
	initialize.Do(func() {
		// Legacy handlers include identifiers and remote errors in attributes.
		slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			switch a.Key {
			case "msg", "level", "time", "retry_at", "code", "count", "late_ms":
				return a
			}
			return slog.Attr{}
		}})))
		runtimeApp, _ = FromEnv()
	})
	if runtimeApp == nil {
		w.WriteHeader(503)
		return
	}
	runtimeApp.Serve(w, r, route)
}
func equal(a, b string) bool {
	x := sha256.Sum256([]byte(a))
	y := sha256.Sum256([]byte(b))
	return b != "" && subtle.ConstantTimeCompare(x[:], y[:]) == 1
}
func (a *App) Connect(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.DB != nil {
		return nil
	}
	d := database.NewDatabase(a.Config, true, false)
	d.SchemaReady = a.schemaReady
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	if err := d.Connect(ctx); err != nil {
		return err
	}
	if err := a.schema(ctx, d.DB); err != nil {
		_ = d.Close(ctx)
		return err
	}
	a.DB = d.DB
	return nil
}
func (a *App) schemaReady(ctx context.Context, db *mongo.Database) (bool, error) {
	var binding struct{ Ready bool }
	err := db.Collection("wh_meta").FindOneAndUpdate(ctx, bson.M{"_id": "binding", "bot": a.ID, "schema": 1, "epoch": a.Epoch},
		bson.M{"$setOnInsert": bson.M{"enabled": true}}, options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)).Decode(&binding)
	return binding.Ready, err
}
func (a *App) schema(ctx context.Context, db *mongo.Database) error {
	ready, err := a.schemaReady(ctx, db)
	if err != nil || ready {
		return err
	}
	indexes := map[string][][]string{
		"wh_events":   {{"next"}, {"actor", "active", "order"}, {"status", "due"}, {"purge"}},
		"wh_sessions": {{"purge"}}, "wh_effects": {{"event"}, {"purge"}},
		"tasks":                 {{"status", "linked", "deadline"}, {"status", "finished_at"}, {"event", "status"}},
		"broadcast_drafts":      {{"status", "created_at"}},
		"broadcast_jobs":        {{"status", "last_reported_at"}},
		"pending_join_requests": {{"users.t"}},
	}
	for name, groups := range indexes {
		models := []mongo.IndexModel{}
		for _, group := range groups {
			var keys bson.D
			for _, k := range group {
				keys = append(keys, bson.E{Key: k, Value: 1})
			}
			m := mongo.IndexModel{Keys: keys}
			if group[0] == "purge" {
				m.Options = options.Index().SetExpireAfterSeconds(0)
			}
			models = append(models, m)
		}
		if _, err := db.Collection(name).Indexes().CreateMany(ctx, models); err != nil {
			return err
		}
	}
	r, err := db.Collection("wh_meta").UpdateOne(ctx, bson.M{"_id": "binding", "bot": a.ID, "schema": 1, "epoch": a.Epoch}, bson.M{"$set": bson.M{"ready": true}})
	if err == nil && r.MatchedCount != 1 {
		return errors.New("binding changed during initialization")
	}
	return err
}
func (a *App) enabled(ctx context.Context) error {
	return a.DB.Collection("wh_meta").FindOne(ctx, bson.M{"_id": "binding", "bot": a.ID, "enabled": true, "epoch": a.Epoch, "schema": 1}).Err()
}
func decodeUpdate(raw []byte) (*gotgbot.Update, int64, error) {
	var u gotgbot.Update
	bad := errors.New("invalid update")
	// Reject duplicate envelope keys before the Go decoder can merge them.
	dec := json.NewDecoder(bytes.NewReader(raw))
	open, e := dec.Token()
	if e != nil || open != json.Delim('{') {
		return nil, 0, bad
	}
	fields := map[string]bool{}
	for dec.More() {
		key, e := dec.Token()
		name, ok := key.(string)
		if e != nil || !ok || fields[name] || len(fields) >= 2 {
			return nil, 0, bad
		}
		switch name {
		case "update_id", "message", "callback_query", "chat_member", "chat_join_request":
		default:
			return nil, 0, bad
		}
		fields[name] = true
		var skip json.RawMessage
		if dec.Decode(&skip) != nil {
			return nil, 0, bad
		}
	}
	if !fields["update_id"] || len(fields) != 2 || json.Unmarshal(raw, &u) != nil || u.UpdateId <= 0 {
		return nil, 0, bad
	}
	n := 0
	var user int64
	if m := u.Message; m != nil {
		n++
		if m.Chat.Id == 0 || m.MessageId <= 0 {
			return nil, 0, bad
		}
		user = m.Chat.Id
		if m.From != nil {
			user = m.From.Id
		}
	}
	if q := u.CallbackQuery; q != nil {
		n++
		user = q.From.Id
		if q.Id == "" || q.Data == "" || len(q.Data) > 64 || q.From.Id <= 0 {
			return nil, 0, bad
		}
	}
	if j := u.ChatJoinRequest; j != nil {
		n++
		user = j.From.Id
		if j.Chat.Id == 0 || j.Date <= 0 || j.From.Id <= 0 {
			return nil, 0, bad
		}
	}
	if m := u.ChatMember; m != nil {
		n++
		if m.Date <= 0 || m.OldChatMember == nil || m.NewChatMember == nil || m.Chat.Id == 0 {
			return nil, 0, bad
		}
		user = m.NewChatMember.MergeChatMember().User.Id
	}
	if n != 1 || user == 0 {
		return nil, 0, bad
	}
	return &u, user, nil
}
func (a *App) Serve(w http.ResponseWriter, r *http.Request, route string) {
	defer func() {
		if recover() != nil {
			slog.Error("Request interrupted")
			w.WriteHeader(503)
		}
	}()
	w.Header().Set("Cache-Control", "no-store")
	method := "POST"
	if route == "health" || route == "ready" {
		method = "GET"
	}
	if r.URL.RawQuery != "" {
		w.WriteHeader(400)
		return
	}
	if r.Method != method {
		w.Header().Set("Allow", method)
		w.WriteHeader(405)
		return
	}
	if route == "health" {
		w.WriteHeader(200)
		return
	}
	if route == "telegram" && (len(r.Header.Values("X-Telegram-Bot-Api-Secret-Token")) != 1 || !equal(r.Header.Get("X-Telegram-Bot-Api-Secret-Token"), a.Secret)) || (route == "recover" || route == "ready") && (len(r.Header.Values("Authorization")) != 1 || !equal(r.Header.Get("Authorization"), "Bearer "+a.Admin)) {
		w.WriteHeader(401)
		return
	}
	size := int64(4096)
	if route == "telegram" {
		size = 1 << 20
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, size))
	if err != nil {
		w.WriteHeader(413)
		return
	}
	var ev Event
	var t Ticket
	now := a.Now().UTC()
	switch route {
	case "telegram":
		u, uid, e := decodeUpdate(raw)
		if e != nil {
			w.WriteHeader(400)
			return
		}
		ev = Event{ID: fmt.Sprintf("%d:u:%d", a.ID, u.UpdateId), Kind: "update", User: uid, Actor: fmt.Sprintf("%d:%d", a.ID, uid), Order: u.UpdateId, Raw: raw, Due: now}
	case "task", "daily":
		if len(r.Header.Values("Upstash-Signature")) != 1 || !a.Signer.Verify(r.Header.Get("Upstash-Signature"), raw, a.Base+"/api/"+route, now) {
			w.WriteHeader(401)
			return
		}
		if json.Unmarshal(raw, &t) != nil || t.Bot != a.ID || t.Epoch != a.Epoch || route == "task" && (t.ID == "" || t.Generation < 1) {
			w.WriteHeader(400)
			return
		}
	case "ready", "recover":
	default:
		w.WriteHeader(404)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 44*time.Second)
	defer cancel()
	if a.Connect(ctx) != nil || a.enabled(ctx) != nil {
		w.WriteHeader(503)
		return
	}
	switch route {
	case "ready":
		w.WriteHeader(200)
		return
	case "daily":
		err = a.daily(ctx)
	case "recover":
		err = a.recoverWork(ctx, 20)
	case "telegram":
		ev, err = a.insert(ctx, ev)
		if err == nil {
			queued := false
			var u gotgbot.Update
			_ = json.Unmarshal(ev.Raw, &u)
			if m := u.Message; m != nil {
				if fields := strings.Fields(m.Text); len(fields) > 0 && m.From != nil && services.IsOwner(m.From.Id, a.Config) && m.Chat.Type == "private" && m.Chat.Id == m.From.Id {
					cmd, _, _ := strings.Cut(strings.ToLower(fields[0]), "@")
					queued = cmd == "/export" || cmd == "/export_files" || cmd == "/exportfiles"
				}
			}
			if q := u.CallbackQuery; q != nil && q.Data == "file:generate" && services.IsOwner(q.From.Id, a.Config) {
				queued = true
			}
			if queued {
				err = a.publish(ctx, ev)
			} else {
				err = a.run(ctx, ev.ID, ev.Generation, true)
			}
		}
	case "task":
		err = a.run(ctx, t.ID, t.Generation, false)
	}
	if err != nil {
		slog.Warn("Request deferred or unavailable")
		w.WriteHeader(503)
		return
	}
	w.WriteHeader(204)
}
