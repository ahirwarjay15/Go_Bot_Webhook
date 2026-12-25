//go:build integration

package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/ahirwarjay15/bot-go/internal/fsm"
	"github.com/ahirwarjay15/bot-go/internal/handlers"
	"github.com/ahirwarjay15/bot-go/internal/services"
	"go.mongodb.org/mongo-driver/v2/bson"
	"strings"
	"testing"
	"time"
)

type wireCall struct {
	Method, Text, Chat, Message, Buttons string
	At                                   time.Time
}

func (f *fake) sent(method string) []wireCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []wireCall
	for _, c := range f.trace {
		if c.Method == method {
			out = append(out, c)
		}
	}
	return out
}
func extra(t *testing.T, a *App, n int, text, fields string) {
	raw := strings.Replace(string(fixtureMessage(n, text)), `"text":`, fields+`,"text":`, 1)
	if c := request(cold(a), "telegram", "POST", []byte(raw), a.Secret); c != 204 {
		t.Fatalf("%s %d", text, c)
	}
}
func click(t *testing.T, a *App, id, mid int, data string) {
	raw := fmt.Sprintf(`{"update_id":%d,"callback_query":{"id":"q%d","from":{"id":42,"first_name":"Test"},"message":{"chat":{"id":42,"type":"private"},"message_id":%d,"date":1000,"reply_markup":{"inline_keyboard":[[{"text":"Test","callback_data":%q}]]}},"data":%q}}`, id, id, mid, data, data)
	if c := request(cold(a), "telegram", "POST", []byte(raw), a.Secret); c != 204 {
		t.Fatal(c)
	}
}
func state(t *testing.T, a *App) string {
	var s session
	if err := a.DB.Collection("wh_sessions").FindOne(t.Context(), bson.M{"_id": "101:42"}).Decode(&s); err != nil {
		t.Fatal(err)
	}
	m, err := fsm.Restore(s.Data)
	if err != nil {
		t.Fatal(err)
	}
	return m.GetState(42, 42)
}
func tick(t *testing.T, a *App, f *fake, i int) {
	if len(f.queue) <= i {
		t.Fatalf("missing ticket %d, calls=%v", i, f.calls)
	}
	f.now = f.queue[i].At
	callback(t, cold(a), f.queue[i])
}

const reply = `"reply_to_message":{"chat":{"id":42,"type":"private"},"message_id":9,"date":1000,"text":"Hello"}`

func TestDraftReplay(t *testing.T) {
	a, f := setup(t)
	f.seconds = 10
	f.flood = "sendMessage"
	extra(t, a, 11, "/pbroadcast", reply)
	tick(t, a, f, 0)
	msgs := f.sent("sendMessage")
	if len(msgs) != 2 || msgs[0].Buttons == "" || msgs[0].Buttons != msgs[1].Buttons || msgs[0].Text != msgs[1].Text {
		t.Fatalf("lost draft %v", msgs)
	}
	var row bson.M
	if err := a.DB.Collection("broadcast_drafts").FindOne(t.Context(), bson.M{"pin_after_send": true}).Decode(&row); err != nil {
		t.Fatal(err)
	}
	click(t, a, 12, 102, "broadcast:yes:"+row["draft_key"].(string))
	tick(t, a, f, 1)
	assertCount(t, a, "broadcast_jobs", bson.M{"status": "completed"}, 1)
}
func TestCancelQueuedDraft(t *testing.T) {
	a, f := setup(t)
	put(t, a, "users", bson.M{"id": "44"})
	put(t, a, "broadcast_drafts", bson.M{"status": "queued", "admin_id": 42, "chat_id": 42, "message_id": 9})
	update(t, a, 2, "/cancel")
	if len(f.queue) > 0 {
		tick(t, a, f, 0)
	}
	if f.calls["copyMessage"] != 0 {
		t.Fatal("sent after cancellation")
	}
}
func TestFloodDurations(t *testing.T) {
	for _, seconds := range []int{1, 10, 60, 600, 3600, 86400, 800000} {
		t.Run(fmt.Sprint(seconds), func(t *testing.T) {
			a, f := setup(t)
			f.flood = "sendMessage"
			f.seconds = seconds
			deadline := f.now.Add(time.Duration(seconds) * time.Second)
			update(t, a, 1, "/file")
			update(t, cold(a), 1, "/file")
			for i := 0; i < 4; i++ {
				if len(f.queue) <= i {
					t.Fatal("no wake")
				}
				w := f.queue[i]
				if w.At.After(f.now.Add(horizon)) {
					t.Fatal("exceeded horizon")
				}
				if !w.At.Before(deadline) {
					if !w.At.Equal(deadline) {
						t.Fatal("deadline changed")
					}
					f.now = deadline.Add(-time.Millisecond)
					callback(t, cold(a), w)
					if f.calls["sendMessage"] != 1 {
						t.Fatal("early")
					}
					tick(t, a, f, i+1)
					callback(t, a, w)
					if f.calls["sendMessage"] != 2 || state(t, a) != handlers.StateFileWaiting {
						t.Fatal("resume", f.calls)
					}
					return
				}
				tick(t, a, f, i)
				if f.calls["sendMessage"] != 1 {
					t.Fatal("early stage")
				}
			}
			t.Fatal("stage loop")
		})
	}
}
func TestOrphanedPublications(t *testing.T) {
	for _, pub := range []string{"new", "publishing", "sent", "processing"} {
		t.Run(pub, func(t *testing.T) {
			a, f := setup(t)
			ctx := t.Context()
			put(t, a, "tasks", bson.M{"status": "pending", "deadline": f.now, "user_id": 42, "message_ids": bson.A{9}})
			if err := a.bridge(ctx, 1); err != nil {
				t.Fatal(err)
			}
			original := f.queue[0]
			set := bson.M{"publication": pub}
			if pub == "processing" {
				set = bson.M{"status": "processing", "owner": "lost"}
			}
			if _, err := a.events().UpdateByID(ctx, original.ID, bson.M{"$set": set}); err != nil {
				t.Fatal(err)
			}
			f.now = f.now.Add(11 * time.Minute)
			if err := cold(a).recoverWork(ctx, 3); err != nil {
				t.Fatal(err)
			}
			tick(t, a, f, 1)
			callback(t, cold(a), original)
			if f.calls["deleteMessages"] != 1 {
				t.Fatal(f.calls)
			}
			assertCount(t, a, "tasks", bson.M{"status": "done"}, 1)
		})
	}
}
func TestTelegramRefusals(t *testing.T) {
	for _, code := range []int{400, 403} {
		a, f := setup(t)
		f.reject = "deleteMessages"
		f.code = code
		put(t, a, "tasks", bson.M{"status": "pending", "deadline": f.now, "user_id": 42, "message_ids": bson.A{9}, "after_delete_snapshot": bson.M{"enabled": true}})
		if err := a.bridge(t.Context(), 1); err != nil {
			t.Fatal(err)
		}
		tick(t, a, f, 0)
		callback(t, cold(a), f.queue[0])
		if code == 400 {
			assertCount(t, a, "tasks", bson.M{"status": "done"}, 1)
		} else {
			assertCount(t, a, "tasks", bson.M{"status": "permanent_failure"}, 1)
			if f.calls["sendMessage"] != 0 {
				t.Fatal("after delete ran")
			}
		}
	}
}
func TestRetryExpiryWhenAckLost(t *testing.T) {
	a, f := setup(t)
	f.uncertain = "deleteMessages"
	put(t, a, "tasks", bson.M{"status": "pending", "deadline": f.now, "user_id": 42, "message_ids": bson.A{9}})
	if err := a.bridge(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	tick(t, a, f, 0)
	f.uncertain = ""
	tick(t, a, f, 1)
	assertCount(t, a, "tasks", bson.M{"status": "done"}, 1)
}
func TestSendTimeoutStopsReplay(t *testing.T) {
	a, _ := setup(t)
	count := 0
	for range 2 {
		run := &attempt{App: a, ctx: t.Context(), ev: Event{ID: "timeout"}, seen: map[string]int{}, budget: time.Now().Add(time.Second)}
		func() {
			defer func() { recover() }()
			run.call(t.Context(), "copyMessage", map[string]any{"chat_id": 42}, func() (json.RawMessage, error) { count++; return nil, context.DeadlineExceeded })
		}()
		if !errors.Is(run.fault, ambiguous) {
			t.Fatal(run.fault)
		}
	}
	if count != 1 {
		t.Fatal(count)
	}
}
func TestExpiredPromptStaysExpired(t *testing.T) {
	a, f := setup(t)
	update(t, a, 1, "/set_start")
	f.now = f.now.Add(25 * time.Hour)
	if _, e := a.DB.Collection("service_locks").InsertOne(t.Context(), bson.M{"_id": "telegram-retry-after", "outgoing": f.now.Add(2 * time.Hour)}); e != nil {
		t.Fatal(e)
	}
	update(t, a, 2, "/stats")
	if len(f.queue) > 0 {
		tick(t, a, f, 0)
	}
	update(t, a, 3, "on")
	assertCount(t, a, "settings", bson.M{"key": "start_message"}, 0)
}
func TestSettingTextParity(t *testing.T) {
	for _, cmd := range []string{"set_start_text", "set_invalid_text", "set_after_delete_text", "set_notice"} {
		t.Run(cmd, func(t *testing.T) {
			a, _ := setup(t)
			extra(t, a, 1, "/"+cmd+" Hello", fmt.Sprintf(`"entities":[{"type":"bold","offset":%d,"length":5}]`, len(cmd)+2))
			filter := bson.M{"text": "<b>Hello</b>"}
			if cmd == "set_notice" {
				filter = bson.M{"notice_entities.0.offset": 0}
			}
			assertCount(t, a, "settings", filter, 1)
		})
	}
}
func TestSettingsPageReadOnly(t *testing.T) {
	a, _ := setup(t)
	update(t, a, 1, "/settings")
	for i, action := range []string{"auto", "after", "start", "invalid", "auto_time", "shortener", "forcejoin", "forcejoin_animation"} {
		click(t, a, i+2, 101, "settings:"+action)
	}
	assertCount(t, a, "settings", bson.M{"key": "settings_panel"}, 1)
	assertCount(t, a, "settings", bson.M{"key": bson.M{"$ne": "settings_panel"}}, 0)
	click(t, a, 10, 101, "settings:auto_time_change")
	assertCount(t, a, "settings", bson.M{"key": "auto_delete", "enabled": false}, 1)
}
func TestMenuAliases(t *testing.T) {
	if len(services.UserCommands) != 1 || len(services.OwnerCommands) != 25 {
		t.Fatal("command change")
	}
}

func TestInterruptedReceipts(t *testing.T) {
	a, _ := setup(t)
	for _, code := range []int{0, 400, 429} {
		ctx, cancel := context.WithCancel(t.Context())
		run := &attempt{App: a, ctx: ctx, ev: Event{ID: fmt.Sprint(code)}, seen: map[string]int{}, budget: time.Now().Add(time.Second)}
		func() {
			defer func() { recover() }()
			run.call(ctx, "deleteMessages", nil, func() (json.RawMessage, error) {
				cancel()
				if code == 0 {
					return json.RawMessage("true"), nil
				}
				return nil, &gotgbot.TelegramError{Code: code, Description: "message to delete not found"}
			})
		}()
		cancel()
		wanted := map[int]string{0: "confirmed", 400: "rejected", 429: "retry"}[code]
		assertCount(t, a, "wh_effects", bson.M{"event": fmt.Sprint(code), "state": wanted}, 1)
		if code == 400 {
			run.ctx = t.Context()
			run.seen = map[string]int{}
			_, e := run.call(run.ctx, "deleteMessages", nil, func() (json.RawMessage, error) { t.Fatal("duplicate"); return nil, nil })
			if e == nil || !strings.Contains(e.Error(), "message to delete not found") {
				t.Fatal(e)
			}
		}
	}
}
func TestRetryBudgetIndependentOfWork(t *testing.T) {
	a, f := setup(t)
	put(t, a, "wh_events", bson.M{"_id": "long", "kind": "invalid", "status": "pending", "attempts": 50, "generation": 1, "active": true})
	if err := a.run(t.Context(), "long", 1, false); err != nil {
		t.Fatal(err)
	}
	if len(f.queue) != 1 {
		t.Fatal("work consumed error budget")
	}
	assertCount(t, a, "wh_events", bson.M{"failures": 1, "status": "retryable"}, 1)
}
func TestIgnoreOtherBot(t *testing.T) {
	a, _ := setup(t)
	update(t, a, 1, "/ban@AnotherBot 98")
	assertCount(t, a, "banned_users", bson.M{"id": ""}, 1)
	update(t, a, 2, "/ban@Fixture101Bot 98")
	assertCount(t, a, "banned_users", bson.M{"id": "98"}, 1)
}
func TestDailyBoundaryAndReplay(t *testing.T) {
	a, f := setup(t)
	f.now = time.Date(2026, 11, 24, 22, 29, 59, 0, time.UTC)
	do := func() {
		raw, _ := json.Marshal(Ticket{Bot: a.ID, Epoch: a.Epoch})
		if request(a, "daily", "POST", raw, signed(raw, a.Base+"/api/daily", "key", f.now)) != 204 {
			t.Fatal("daily")
		}
	}
	do()
	put(t, a, "broadcast_drafts", bson.M{"admin_id": 1, "status": "draft", "created_at": f.now.Add(-48 * time.Hour), "event": "pending"})
	put(t, a, "broadcast_drafts", bson.M{"admin_id": 2, "status": "draft", "created_at": f.now.Add(-48 * time.Hour), "presented_at": f.now.Add(-48 * time.Hour), "event": "old"})
	do()
	assertCount(t, a, "broadcast_drafts", bson.M{}, 2)
	f.now = f.now.Add(time.Second)
	do()
	do()
	assertCount(t, a, "broadcast_drafts", bson.M{}, 1)
	assertCount(t, a, "broadcast_drafts", bson.M{"event": "pending"}, 1)
}

func TestExpiredPromptBehindPriorUpdate(t *testing.T) {
	a, f := setup(t)
	update(t, a, 1, "/set_start")
	f.now = f.now.Add(25 * time.Hour)
	_, err := a.insert(t.Context(), Event{ID: "101:u:2", Kind: "update", Due: f.now, User: 42, Actor: "101:42", Order: 2, Raw: fixtureMessage(2, "on")})
	if err != nil {
		t.Fatal(err)
	}
	update(t, cold(a), 3, "/stats")
	assertCount(t, a, "wh_events", bson.M{"reason": "ordered"}, 1)
	update(t, cold(a), 2, "on")
	assertCount(t, a, "settings", bson.M{"key": "start_message"}, 0)
}

func TestDisconnectedAtReceipt(t *testing.T) {
	a, f := setup(t)
	b := cold(a)
	b.DB = nil
	ctx := t.Context()
	if err := b.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	calls := 0
	for _, app := range []*App{b, a} {
		run := &attempt{App: app, ctx: ctx, ev: Event{ID: "interrupted"}, seen: map[string]int{}, budget: time.Now().Add(time.Second)}
		func() {
			defer func() {
				if recover() != stop {
					t.Error("expected suspension")
				}
			}()
			run.call(ctx, "copyMessage", map[string]any{"message_id": 5}, func() (json.RawMessage, error) {
				calls++
				if err := b.DB.Client().Disconnect(ctx); err != nil {
					t.Fatal(err)
				}
				return json.RawMessage(`{"message_id": 8}`), nil
			})
		}()
		if app == a && !errors.Is(run.fault, ambiguous) {
			t.Fatalf("replayed a lost receipt: %v", run.fault)
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
	assertCount(t, a, "wh_effects", bson.M{"state": "sending"}, 1)
	if request(b, "telegram", "POST", fixtureMessage(4, "/stats"), a.Secret) != 503 {
		t.Fatal("acknowledged disconnected database")
	}
	assertCount(t, a, "wh_events", bson.M{}, 0)
	update(t, cold(a), 4, "/stats")
	if f.calls["sendMessage"] != 1 {
		t.Fatal(f.calls)
	}
}

func TestTemporaryReadFailure(t *testing.T) {
	a, _ := setup(t)
	for _, code := range []int{408, 500, 503} {
		run := &attempt{App: a, ctx: t.Context(), budget: time.Now().Add(time.Second)}
		func() {
			defer func() {
				if recover() != stop {
					t.Error("expected retry")
				}
			}()
			run.call(t.Context(), "getChatMember", nil, func() (json.RawMessage, error) {
				return nil, &gotgbot.TelegramError{Code: code}
			})
		}()
		if run.fault == nil || services.IsTelegramAPIError(run.fault) || errors.Is(run.fault, ambiguous) {
			t.Fatal(code, run.fault)
		}
	}
}
