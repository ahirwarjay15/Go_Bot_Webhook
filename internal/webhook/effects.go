package webhook

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/ahirwarjay15/bot-go/internal/services"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type effect struct {
	State    string
	Response []byte
	Code     int
}

func (t *attempt) abort(err error) { t.fault = err; panic(stop) }
func (t *attempt) check(err error) {
	if err != nil {
		t.abort(err)
	}
}

// The original handlers include best-effort API calls. Unwind the synchronous
// dispatch on a deferred operation so they cannot consume a retry as a failure.
func (t *attempt) pause(until time.Time) {
	t.until = until
	panic(stop)
}
func (t *attempt) gate() {
	var lock struct{ Outgoing time.Time }
	err := t.DB.Collection("service_locks").FindOne(t.ctx, bson.M{"_id": "telegram-retry-after"}).Decode(&lock)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		t.abort(err)
	}
	if lock.Outgoing.After(t.Now()) {
		t.pause(lock.Outgoing)
	}
}
func (t *attempt) call(ctx context.Context, method string, p map[string]any, send func() (json.RawMessage, error)) (json.RawMessage, error) {
	switch method {
	case "getUpdates", "setWebhook", "deleteWebhook":
		t.abort(errors.New("forbidden runtime method"))
	}
	read := strings.HasPrefix(method, "get")
	var key string
	coll := t.DB.Collection("wh_effects")
	if !read {
		// JSON encoding sorts string map keys. Separate intentional repetitions
		// and keep item identities stable across chunk boundaries.
		payload, err := json.Marshal(p)
		if err != nil && method != "sendDocument" {
			t.abort(err)
		}
		base := fmt.Sprintf("%s:%s:%s:%x", t.ev.ID, services.Step(ctx), method, sha256.Sum256(payload))
		t.seen[base]++
		key = fmt.Sprintf("%s:%d", base, t.seen[base])
		var old effect
		err = coll.FindOne(t.ctx, bson.M{"_id": key}).Decode(&old)
		if err == nil {
			switch old.State {
			case "confirmed":
				return old.Response, nil
			case "rejected":
				return nil, &gotgbot.TelegramError{Method: method, Code: old.Code, Description: "previous rejection"}
			case "sending", "ambiguous":
				// An interrupted delete can safely be repeated against exactly
				// the same IDs. A send has no equivalent idempotency guarantee.
				if method == "deleteMessage" || method == "deleteMessages" {
					r, e := coll.UpdateOne(t.ctx, bson.M{"_id": key, "state": old.State}, bson.M{"$set": bson.M{"state": "retry"}})
					t.check(e)
					if r.MatchedCount != 1 {
						t.abort(lost)
					}
					break
				}
				if t.ev.Kind == "broadcast" && (method == "copyMessage" || method == "pinChatMessage") {
					return nil, ambiguous
				}
				t.abort(ambiguous)
			case "retry":
			default:
				t.abort(lost)
			}
		} else if !errors.Is(err, mongo.ErrNoDocuments) {
			t.abort(err)
		}
	}
	if time.Now().After(t.budget) || t.calls >= 55 {
		t.pause(t.Now().Add(time.Second))
	}
	t.gate()
	if !read {
		_, err := coll.UpdateOne(t.ctx, bson.M{"_id": key, "state": "retry"}, bson.M{"$set": bson.M{"event": t.ev.ID, "method": method, "state": "sending", "updated": t.Now().UTC()}}, options.UpdateOne().SetUpsert(true))
		t.check(err)
	}
	t.calls++
	raw, err := send()
	record := func(fields bson.M) {
		if read {
			return
		}
		fields["updated"] = t.Now().UTC()
		result, e := coll.UpdateOne(t.ctx, bson.M{"_id": key, "state": "sending"}, bson.M{"$set": fields})
		t.check(e)
		if result.ModifiedCount != 1 {
			t.abort(lost)
		}
	}
	if delay, ok := services.RetryAfterSeconds(err); ok {
		until := ceil(t.Now().Add(time.Duration(delay) * time.Second))
		t.until = until
		checkpoint, cancel := context.WithTimeout(context.WithoutCancel(t.ctx), 3*time.Second)
		defer cancel()
		r, e := t.DB.Collection("service_locks").UpdateOne(checkpoint, bson.M{"_id": "telegram-retry-after"}, bson.M{"$max": bson.M{"outgoing": until}}, options.UpdateOne().SetUpsert(true))
		t.check(e)
		if r.ModifiedCount+r.UpsertedCount > 0 {
			slog.Warn("Telegram FloodWait persisted", "retry_at", until)
		}
		record(bson.M{"state": "retry", "retry_at": until})
		// The destination journal has its own sending state. Let it return to
		// ready on a confirmed rejection before unwinding the generation.
		if t.ev.Kind == "anime" && method == "sendMessage" {
			return nil, err
		}
		panic(stop)
	}
	if read {
		if err != nil && !services.IsTelegramBadRequest(err) && !services.IsTelegramForbidden(err) {
			t.abort(err)
		}
		return raw, err
	}
	if err == nil {
		if strings.HasPrefix(method, "send") || method == "copyMessage" || method == "forwardMessage" {
			var ack struct {
				ID int64 `json:"message_id"`
			}
			if json.Unmarshal(raw, &ack) != nil || ack.ID <= 0 {
				err = ambiguous
			}
		}
	}
	if err == nil && (method == "deleteMessages" || method == "deleteMessage") && string(raw) != "true" {
		err = ambiguous
	}
	if err == nil {
		record(bson.M{"state": "confirmed", "response": []byte(raw)})
		return raw, nil
	}
	var tg *gotgbot.TelegramError
	if errors.As(err, &tg) && tg.Code >= 400 && tg.Code < 500 && tg.Code != 408 {
		if tg.Code == 429 {
			record(bson.M{"state": "retry"})
			t.pause(t.Now().Add(time.Minute))
		}
		record(bson.M{"state": "rejected", "code": tg.Code})
		return nil, err
	}
	if method == "deleteMessages" || method == "deleteMessage" {
		// Deleting a fixed set of IDs is idempotent, including already missing IDs.
		record(bson.M{"state": "retry"})
		t.pause(t.Now().Add(time.Minute))
	}
	record(bson.M{"state": "ambiguous"})
	if t.ev.Kind == "broadcast" && (method == "copyMessage" || method == "pinChatMessage") || t.ev.Kind == "anime" && method == "sendMessage" {
		return nil, ambiguous
	}
	t.abort(ambiguous)
	return nil, ambiguous
}
