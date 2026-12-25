//go:build integration

package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/ahirwarjay15/bot-go/internal/config"
	"github.com/ahirwarjay15/bot-go/internal/database"
	"github.com/ahirwarjay15/bot-go/internal/fsm"
	"github.com/ahirwarjay15/bot-go/internal/handlers"
	"github.com/ahirwarjay15/bot-go/internal/services"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/event"
	"maps"
	"net/http"
	"net/http/httptest"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type wake struct {
	Ticket
	At time.Time
}
type fake struct {
	mu        sync.Mutex
	queue     []wake
	calls     map[string]int
	now       time.Time
	fail      bool
	flood     string
	uncertain string
	seconds   int
	reject    string
	code      int
	denied    bool
	left      bool
	trace     []wireCall
}

func (f *fake) Publish(_ context.Context, t Ticket, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return errors.New("quota")
	}
	f.queue = append(f.queue, wake{t, at})
	return nil
}
func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	method := path.Base(r.URL.Path)
	f.calls[method]++
	f.trace = append(f.trace, wireCall{method, r.FormValue("text"), r.FormValue("chat_id"), r.FormValue("message_id"), r.FormValue("reply_markup"), time.Now()})
	if f.reject == method {
		w.WriteHeader(f.code)
		fmt.Fprintf(w, `{"ok":false,"error_code":%d,"description":"Bad Request: message to delete not found"}`, f.code)
		return
	}
	if f.flood == method {
		f.flood = ""
		w.WriteHeader(429)
		delay := f.seconds
		if delay == 0 {
			delay = 800000
		}
		fmt.Fprintf(w, `{"ok":false,"error_code":429,"description":"retry later","parameters":{"retry_after":%d}}`, delay)
		return
	}
	if f.uncertain == method {
		w.WriteHeader(502)
		fmt.Fprint(w, "?")
		return
	}
	result := "true"
	switch method {
	case "getMe":
		result = `{"id":101,"first_name":"fixture","is_bot":true,"username":"Fixture101Bot"}`
	case "getChat":
		result = `{"id":-345,"type":"channel","title":"Test"}`
	case "getChatMember":
		result = `{"status":"administrator","user":{"id":101,"is_bot":true},"can_post_messages":true}`
		if f.denied {
			result = strings.Replace(result, `"can_post_messages":true`, `"can_post_messages":false`, 1)
		}
		if f.left {
			result = `{"status":"left","user":{"id":42,"is_bot":false}}`
		}
	case "sendMessage", "sendDocument", "copyMessage", "editMessageText":
		result = fmt.Sprintf(`{"chat":{"id":42,"type":"private"},"message_id":%d}`, 100+f.calls[method])
	}
	fmt.Fprintf(w, `{"ok":true,"result":%s}`, result)
}
func setup(t *testing.T) (*App, *fake) {
	t.Helper()
	f := &fake{now: time.Now().UTC().Truncate(time.Millisecond), calls: map[string]int{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	source := int64(-101)
	cfg := &config.Settings{BotToken: "101:dummy", OwnerIDs: []int64{42}, SourceChannelID: &source, MongoDBURI: "mongodb://127.0.0.1:27099/?replicaSet=local", MongoDBDBName: "fixture_" + bson.NewObjectID().Hex()}
	client := services.NewNoPreviewBotClient().BaseBotClient
	client.DefaultRequestOpts = &gotgbot.RequestOpts{APIURL: srv.URL}
	a := &App{ID: 101, Epoch: "test", Secret: "secret", Base: "https://fixture.invalid", Config: cfg, Queue: f, Signer: QStash{Current: "key"}, Now: func() time.Time { return f.now }, Client: client}
	if err := a.Connect(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ctx := context.Background(); a.DB.Drop(ctx); a.DB.Client().Disconnect(ctx) })
	return a, f
}
func cold(a *App) *App {
	return &App{ID: a.ID, Epoch: a.Epoch, Secret: a.Secret, Base: a.Base, Config: a.Config, Queue: a.Queue, Signer: a.Signer, Now: a.Now, Client: a.Client, DB: a.DB}
}
func fixtureMessage(id int, text string) []byte {
	return []byte(fmt.Sprintf(`{"update_id":%d,"message":{"message_id":%d,"chat":{"id":42,"type":"private"},"from":{"id":42,"first_name":"Test"},"text":%q}}`, id, id, text))
}
func update(t *testing.T, a *App, id int, text string) {
	t.Helper()
	if c := request(a, "telegram", "POST", fixtureMessage(id, text), a.Secret); c != 204 {
		t.Fatal("telegram", c, id)
	}
}
func callback(t *testing.T, a *App, w wake) {
	t.Helper()
	data, _ := json.Marshal(w.Ticket)
	if c := request(a, "task", "POST", data, signed(data, a.Base+"/api/task", "key", a.Now())); c != 204 {
		t.Fatal("task", c, w)
	}
}
func put(t *testing.T, a *App, name string, doc bson.M) {
	t.Helper()
	if _, err := a.DB.Collection(name).InsertOne(t.Context(), doc); err != nil {
		t.Fatal(err)
	}
}
func assertCount(t *testing.T, a *App, name string, filter bson.M, want int64) {
	t.Helper()
	got, err := a.DB.Collection(name).CountDocuments(t.Context(), filter)
	if err != nil || got != want {
		t.Fatalf("%s %v count=%d want=%d err=%v", name, filter, got, want, err)
	}
}
func TestConcurrentUpdatesAndSession(t *testing.T) {
	a, f := setup(t)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if c := request(cold(a), "telegram", "POST", fixtureMessage(20, "/set_auto_delete_time"), a.Secret); c != 204 {
				t.Error(c)
			}
		})
	}
	wg.Wait()
	if f.calls["sendMessage"] != 1 {
		t.Fatal(f.calls)
	}
	update(t, cold(a), 21, "15")
	assertCount(t, a, "settings", bson.M{"key": "auto_delete", "minutes": 15, "enabled": false}, 1)
	update(t, a, 8, "/set_auto_delete on")
	assertCount(t, a, "settings", bson.M{"key": "auto_delete", "enabled": true}, 1)
	assertCount(t, a, "wh_events", bson.M{"status": "completed"}, 3)
}

const start = "/start Abc1234abcdefghijklmno"

func seed(t *testing.T, a *App) {
	put(t, a, "files", bson.M{"key": "Abc1234", "id": "5,6"})
	put(t, a, "settings", bson.M{"key": "auto_delete", "enabled": true, "minutes": 2})
	put(t, a, "settings", bson.M{"key": "after_delete", "enabled": true, "text": "Done", "callback_button_enabled": true, "callback_button_text": "Close"})
}
func TestBatchExpiryDeployment(t *testing.T) {
	a, f := setup(t)
	seed(t, a)
	update(t, a, 1, start)
	update(t, cold(a), 1, start)
	if len(f.queue) != 1 || f.calls["copyMessage"] != 2 {
		t.Fatal(f.calls, f.queue)
	}
	w := f.queue[0]
	if w.At.Sub(f.now) < 119*time.Second {
		t.Fatal(w)
	}
	callback(t, a, w)
	if len(f.queue) != 2 || f.calls["deleteMessages"] != 0 {
		t.Fatal(f.calls, f.queue)
	}
	f.now = f.queue[1].At.Add(3 * time.Second)
	callback(t, cold(a), w)
	callback(t, cold(a), f.queue[1])
	callback(t, a, f.queue[1])
	if f.calls["deleteMessages"] != 1 || f.calls["editMessageText"] != 1 {
		t.Fatal(f.calls)
	}
	assertCount(t, a, "tasks", bson.M{"status": "done", "message_ids": bson.A{101, 102}}, 1)
}
func TestFloodHorizonAndRecovery(t *testing.T) {
	a, f := setup(t)
	seed(t, a)
	f.flood = "copyMessage"
	update(t, a, 2, start)
	if len(f.queue) != 1 || f.queue[0].At != f.now.Add(horizon) {
		t.Fatal(f.calls, f.queue)
	}
	f.now = f.queue[0].At
	callback(t, cold(a), f.queue[0])
	if len(f.queue) != 2 || f.calls["copyMessage"] != 1 || f.queue[1].At.Sub(f.now) != 800000*time.Second-horizon {
		t.Fatal(f.calls, f.queue)
	}
	f.now = f.queue[1].At
	callback(t, cold(a), f.queue[1])
	if f.calls["copyMessage"] != 3 || len(f.queue) != 3 {
		t.Fatal(f.calls, f.queue)
	}
}
func TestPublicationFailureCancelled(t *testing.T) {
	a, f := setup(t)
	seed(t, a)
	f.fail = true
	if code := request(a, "telegram", "POST", fixtureMessage(3, start), a.Secret); code != 503 {
		t.Fatal(code)
	}
	f.fail = false
	f.now = f.now.Add(2 * time.Minute)
	if err := cold(a).recoverWork(t.Context(), 5); err != nil {
		t.Fatal(err)
	}
	if len(f.queue) != 1 {
		t.Fatal(f.queue)
	}
	_, e := a.DB.Collection("tasks").UpdateOne(t.Context(), bson.M{}, bson.M{"$set": bson.M{"status": "cancelled"}})
	if e != nil {
		t.Fatal(e)
	}
	f.now = f.queue[0].At
	callback(t, a, f.queue[0])
	if f.calls["deleteMessages"] != 0 || f.calls["copyMessage"] != 2 {
		t.Fatal(f.calls)
	}
}
func TestAmbiguousAndBinding(t *testing.T) {
	a, f := setup(t)
	f.uncertain = "sendMessage"
	update(t, a, 1, "/file")
	update(t, a, 1, "/file")
	assertCount(t, a, "wh_events", bson.M{"status": "ambiguous"}, 1)
	if f.calls["sendMessage"] != 1 {
		t.Fatal(f.calls)
	}
	b := cold(a)
	b.ID++
	if b.enabled(t.Context()) == nil || b.schema(t.Context(), a.DB) == nil {
		t.Fatal("database shared")
	}
	b = cold(a)
	b.Epoch = "retired"
	if request(b, "telegram", "POST", fixtureMessage(2, "/file"), b.Secret) != 503 {
		t.Fatal("epoch")
	}
}
func TestLinksPicker(t *testing.T) {
	a, _ := setup(t)
	update(t, a, 1, "/link_channel")
	raw := strings.Replace(string(fixtureMessage(2, "")), `"text":""`, `"chat_shared":{"request_id":5201,"chat_id":-345}`, 1)
	if request(cold(a), "telegram", "POST", []byte(raw), a.Secret) != 204 {
		t.Fatal("picker")
	}
	assertCount(t, a, "settings", bson.M{"key": "anime_links_channel", "chat_id": -345}, 1)
}
func TestDBUnavailable(t *testing.T) {
	a, _ := setup(t)
	b := cold(a)
	b.DB = nil
	cfg := *b.Config
	cfg.MongoDBURI = "invalid"
	b.Config = &cfg
	if c := request(b, "telegram", "POST", fixtureMessage(1, "/start"), a.Secret); c != 503 {
		t.Fatal(c)
	}
	assertCount(t, a, "wh_events", bson.M{}, 0)
}

func TestBroadcastResumePinCancel(t *testing.T) {
	a, f := setup(t)
	put(t, a, "users", bson.M{"id": "42,43,44"})
	put(t, a, "broadcast_drafts", bson.M{"status": "queued", "admin_id": 42, "chat_id": 42, "message_id": 99, "pin_after_send": true})
	if err := a.bridge(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	f.flood = "pinChatMessage"
	callback(t, a, f.queue[0])
	if f.calls["copyMessage"] != 1 || len(f.queue) != 2 {
		t.Fatal(f.calls, f.queue)
	}
	f.now = f.now.Add(800001 * time.Second)
	callback(t, cold(a), f.queue[1])
	callback(t, a, f.queue[0])
	if f.calls["copyMessage"] != 3 || f.calls["pinChatMessage"] != 4 {
		t.Fatal(f.calls, f.queue)
	}
	assertCount(t, a, "broadcast_recipients", bson.M{"status": "sent", "pin_status": "pinned"}, 3)
	assertCount(t, a, "broadcast_jobs", bson.M{"status": "completed"}, 1)
	put(t, a, "broadcast_drafts", bson.M{"status": "queued", "admin_id": 42, "chat_id": 42, "message_id": 100})
	if err := a.bridge(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	update(t, a, 100, "/cancel")
	callback(t, cold(a), f.queue[2])
	if f.calls["copyMessage"] != 3 {
		t.Fatal(f.calls)
	}
}
func TestAfterDeleteDeferredAndAmbiguous(t *testing.T) {
	for _, unknown := range []bool{false, true} {
		a, f := setup(t)
		put(t, a, "tasks", bson.M{"status": "pending", "deadline": f.now, "user_id": 42, "message_ids": bson.A{12}, "after_delete_snapshot": bson.M{"enabled": true, "text": "Done"}})
		if err := a.bridge(t.Context(), 2); err != nil {
			t.Fatal(err)
		}
		if unknown {
			f.uncertain = "sendMessage"
		} else {
			f.flood = "sendMessage"
		}
		callback(t, a, f.queue[0])
		callback(t, a, f.queue[0])
		if unknown {
			assertCount(t, a, "wh_events", bson.M{"status": "ambiguous"}, 1)
			if f.calls["sendMessage"] != 1 {
				t.Fatal(f.calls)
			}
		} else {
			f.now = f.now.Add(800001 * time.Second)
			callback(t, cold(a), f.queue[1])
			assertCount(t, a, "tasks", bson.M{"status": "done"}, 1)
			if f.calls["sendMessage"] != 2 {
				t.Fatal(f.calls)
			}
		}
		if f.calls["deleteMessages"] != 1 {
			t.Fatal(f.calls)
		}
	}
}
func TestEvictedAfterTelegramAck(t *testing.T) {
	a, f := setup(t)
	ctx := t.Context()
	e, err := a.insert(ctx, Event{ID: "evicted", Kind: "update", Due: f.now, User: 42, Actor: "101:42", Order: 7, Raw: fixtureMessage(7, "/file")})
	if err != nil {
		t.Fatal(err)
	}
	// Simulate the acknowledgement committed before the handler could
	// commit the FSM and release the event.
	e.Owner, e.Next = "evicted-owner", f.now.Add(lease)
	_, err = a.events().UpdateOne(ctx, bson.M{"_id": e.ID}, bson.M{"$set": bson.M{"status": "processing", "owner": e.Owner, "next": e.Next}})
	if err != nil {
		t.Fatal(err)
	}
	store, _ := fsm.Restore(nil)
	run := attempt{App: a, ctx: services.WithScope(ctx, e.ID), ev: e, store: store, seen: map[string]int{}, budget: time.Now().Add(10 * time.Second)}
	if err = run.execute(); err != nil {
		t.Fatal(err)
	}
	if f.calls["sendMessage"] != 1 {
		t.Fatal(f.calls)
	}
	f.now = f.now.Add(lease + time.Millisecond)
	if err = cold(a).recoverWork(ctx, 2); err != nil {
		t.Fatal(err)
	}
	callback(t, cold(a), f.queue[0])
	if f.calls["sendMessage"] != 1 {
		t.Fatal("replayed", f.calls)
	}
	assertCount(t, a, "wh_events", bson.M{"status": "completed"}, 1)
}
func TestIdleAndLatency(t *testing.T) {
	a, f := setup(t)
	var commands atomic.Int64
	cfg := *a.Config
	d := database.NewDatabase(&cfg, true, false)
	d.SchemaReady = a.schemaReady
	d.Monitor = &event.CommandMonitor{Started: func(_ context.Context, _ *event.CommandStartedEvent) { commands.Add(1) }}
	ctx := t.Context()
	startTime := time.Now()
	if err := d.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	defer d.Close(context.Background())
	if err := a.schema(ctx, d.DB); err != nil {
		t.Fatal(err)
	}
	a.DB = d.DB
	initElapsed := time.Since(startTime)
	put(t, a, "files", bson.M{"key": "Abc1234", "id": "5"})
	put(t, a, "settings", bson.M{"key": "animation", "file_animation_text": "Blink"})
	before := commands.Load()
	started := time.Now()
	update(t, a, 1, start)
	t.Logf("fresh pool + schema %v, first delivery %v, commands %d", initElapsed, time.Since(started), commands.Load()-before)
	var samples []time.Duration
	before = commands.Load()
	for n := 2; n <= 21; n++ {
		started = time.Now()
		update(t, a, n, start)
		samples = append(samples, time.Since(started))
	}
	slices.Sort(samples)
	t.Logf("warm n=20 p50=%v p95=%v mongo commands=%.1f", samples[9], samples[18], float64(commands.Load()-before)/20)
	if f.calls["copyMessage"] != 21 {
		t.Fatal(f.calls)
	}
	before = commands.Load()
	calls := maps.Clone(f.calls)
	time.Sleep(time.Second)
	if commands.Load() != before || !maps.Equal(f.calls, calls) || len(f.queue) != 0 {
		t.Fatal("unexpected idle activity")
	}
	t.Log("idle 1s zero application commands, Telegram requests and publications")
}

func TestAnimeEventAcrossInstances(t *testing.T) {
	a, f := setup(t)
	put(t, a, "settings", bson.M{"key": "anime_links_channel", "channel": "bot:101", "chat_id": -345})
	update(t, a, 1, "/anime")
	for _, n := range []int{2, 3} {
		raw := strings.Replace(string(fixtureMessage(n, "")), `"text":""`, `"document":{"file_id":"test","file_unique_id":"same","file_name":"episode.mkv"},"caption":"Episode"`, 1)
		if request(cold(a), "telegram", "POST", []byte(raw), a.Secret) != 204 {
			t.Fatal("collect")
		}
	}
	raw := []byte(`{"update_id":4,"callback_query":{"id":"id","from":{"id":42,"first_name":"Test"},"message":{"chat":{"id":42,"type":"private"},"message_id":102,"date":1000},"data":"anime:generate"}}`)
	if c := request(cold(a), "telegram", "POST", raw, a.Secret); c != 204 || len(f.queue) != 1 {
		t.Fatal("generate", c, f.calls, f.queue)
	}
	f.now = f.queue[0].At
	callback(t, cold(a), f.queue[0])
	callback(t, a, f.queue[0])
	assertCount(t, a, "anime_link_deliveries", bson.M{"state": "sent"}, 1)
	if f.calls["copyMessage"] != 1 {
		t.Fatal(f.calls)
	}
}
func TestMaintenanceIdempotent(t *testing.T) {
	a, f := setup(t)
	put(t, a, "tasks", bson.M{"status": "unknown", "finished_at": f.now.Add(-10 * 24 * time.Hour)})
	put(t, a, "tasks", bson.M{"status": "done", "finished_at": f.now.Add(-10 * 24 * time.Hour)})
	put(t, a, "pending_join_requests", bson.M{"users": bson.A{bson.M{"t": f.now.Add(-30 * 24 * time.Hour)}}})
	put(t, a, "broadcast_drafts", bson.M{"status": "draft", "created_at": f.now.Add(-25 * time.Hour)})
	for range 2 {
		if err := a.daily(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	assertCount(t, a, "tasks", bson.M{"status": "unknown"}, 1)
	assertCount(t, a, "tasks", bson.M{"status": "done"}, 0)
	assertCount(t, a, "pending_join_requests", bson.M{}, 0)
	assertCount(t, a, "broadcast_drafts", bson.M{}, 0)
}

func TestPartialDeliveryStillExpires(t *testing.T) {
	a, f := setup(t)
	seed(t, a)
	f.uncertain = "sendMessage"
	update(t, a, 1, start)
	assertCount(t, a, "wh_events", bson.M{"status": "ambiguous"}, 1)
	assertCount(t, a, "tasks", bson.M{"status": "pending", "partial": true, "message_ids": bson.A{101, 102}}, 1)
	if len(f.queue) != 1 {
		t.Fatal(f.queue)
	}
	f.uncertain = ""
	f.now = f.queue[0].At
	callback(t, a, f.queue[0])
	if f.calls["deleteMessages"] != 1 {
		t.Fatal(f.calls)
	}
}
func TestToggleCheckpoint(t *testing.T) {
	a, _ := setup(t)
	ctx := services.WithScope(t.Context(), "test-op")
	for _, val := range []bool{true, false} {
		if err := handlers.PatchSetting(ctx, a.DB, "start_message", bson.M{"enabled": val}, nil); err != nil {
			t.Fatal(err)
		}
	}
	assertCount(t, a, "settings", bson.M{"enabled": true}, 1)
}

func TestInterruptedDeleteAndFreshClient(t *testing.T) {
	a, f := setup(t)
	b := cold(a)
	b.DB = nil
	if err := b.Connect(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer b.DB.Client().Disconnect(context.Background())
	c := cold(a)
	c.ID++
	c.DB = nil
	if c.Connect(t.Context()) == nil {
		t.Fatal("second bot obtained database")
	}
	assertCount(t, a, "wh_meta", bson.M{"ready": true, "bot": a.ID}, 1)
	ctx := t.Context()
	params := map[string]any{"chat_id": 42, "message_id": 1}
	attemptFor := func(app *App) *attempt {
		return &attempt{App: app, ctx: ctx, ev: Event{ID: "deletion"}, seen: map[string]int{}, budget: time.Now().Add(time.Second)}
	}
	t1 := attemptFor(a)
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("no interruption")
			}
		}()
		t1.call(ctx, "deleteMessage", params, func() (json.RawMessage, error) { panic("evicted") })
	}()
	assertCount(t, b, "wh_effects", bson.M{"state": "sending"}, 1)
	calls := 0
	for _, app := range []*App{b, a} {
		_, err := attemptFor(app).call(ctx, "deleteMessage", params, func() (json.RawMessage, error) { calls++; return json.RawMessage("true"), nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 || len(f.queue) > 0 {
		t.Fatal("unexpected calls", calls)
	}
	assertCount(t, b, "wh_effects", bson.M{"state": "confirmed"}, 1)
}

func TestFailedClaimReleasedForImmediateRetry(t *testing.T) {
	a, f := setup(t)
	ctx := t.Context()
	// Reject session ownership writes so that run fails after claiming an
	// update but before dispatch. The real webhook retry must recover it.
	command := bson.D{{Key: "collMod", Value: "wh_sessions"}, {Key: "validator", Value: bson.M{"owner": bson.M{"$exists": false}}}}
	if err := a.DB.RunCommand(ctx, command).Err(); err != nil {
		t.Fatal(err)
	}
	raw := fixtureMessage(77, "/file")
	if code := request(a, "telegram", "POST", raw, a.Secret); code != 503 {
		t.Fatal("expected failed claim", code)
	}
	assertCount(t, a, "wh_events", bson.M{"status": "processing", "next": bson.M{"$lte": f.now}}, 1)
	if err := a.DB.RunCommand(ctx, bson.D{{Key: "collMod", Value: "wh_sessions"}, {Key: "validator", Value: bson.M{}}}).Err(); err != nil {
		t.Fatal(err)
	}
	update(t, cold(a), 77, "/file")
	assertCount(t, a, "wh_events", bson.M{"status": "completed"}, 1)
	if f.calls["sendMessage"] != 1 {
		t.Fatal(f.calls)
	}
}

func TestFailedClaimCannotReleaseNewOwner(t *testing.T) {
	a, f := setup(t)
	ctx := t.Context()
	e, err := a.insert(ctx, Event{ID: "reassigned", Kind: "update", Due: f.now})
	if err != nil {
		t.Fatal(err)
	}
	e.Owner = "old"
	if _, err := a.events().UpdateByID(ctx, e.ID, bson.M{"$set": bson.M{"owner": "new", "status": "processing", "next": f.now.Add(lease)}}); err != nil {
		t.Fatal(err)
	}
	a.releaseFailedClaim(ctx, e)
	assertCount(t, a, "wh_events", bson.M{"_id": e.ID, "owner": "new", "next": f.now.Add(lease)}, 1)
}
