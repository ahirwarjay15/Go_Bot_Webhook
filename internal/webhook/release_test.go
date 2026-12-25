//go:build integration

package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/ahirwarjay15/bot-go/internal/config"
	"github.com/ahirwarjay15/bot-go/internal/handlers"
	"github.com/ahirwarjay15/bot-go/internal/services"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func parallelRequests(t *testing.T, n int, fn func(int) int) {
	t.Helper()
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Go(func() {
			<-start
			if c := fn(i); c != 204 {
				t.Errorf("request %d returned %d", i, c)
			}
		})
	}
	close(start)
	wg.Wait()
}

func memberMessage(id, uid int, text string) []byte {
	return []byte(strings.ReplaceAll(string(fixtureMessage(id, text)), `"id":42`, fmt.Sprintf(`"id":%d`, uid)))
}

func ticketStatus(a *App, w wake) int {
	raw, _ := json.Marshal(w.Ticket)
	return request(cold(a), "task", "POST", raw, signed(raw, a.Base+"/api/task", "key", a.Now()))
}

func TestReleaseFanIn(t *testing.T) {
	a, f := setup(t)
	put(t, a, "files", bson.M{"key": "Abc1234", "id": "5"})
	for i, n := range []int{1, 10, 50, 100} {
		raw := fixtureMessage(i+1, start)
		parallelRequests(t, n, func(int) int { return request(cold(a), "telegram", "POST", raw, a.Secret) })
		if f.calls["copyMessage"] != i+1 {
			t.Fatal("duplicate file", f.calls)
		}
		put(t, a, "tasks", bson.M{"status": "pending", "user_id": 42, "deadline": f.now, "message_ids": bson.A{7}})
		if err := a.bridge(t.Context(), 1); err != nil {
			t.Fatal(err)
		}
		w := f.queue[len(f.queue)-1]
		parallelRequests(t, n, func(int) int { return ticketStatus(a, w) })
		if f.calls["deleteMessages"] != i+1 {
			t.Fatal("duplicate delete", f.calls)
		}
		t.Logf("n=%d one copy and one expiry", n)
	}
	assertCount(t, a, "tasks", bson.M{"status": "done"}, 4)
}

func TestReleaseTaskFence(t *testing.T) {
	a, f := setup(t)
	ctx := t.Context()
	id := bson.NewObjectID()
	put(t, a, "tasks", bson.M{"_id": id, "status": "pending", "deadline": f.now, "user_id": 42, "message_ids": bson.A{7}})
	if err := a.bridge(ctx, 1); err != nil {
		t.Fatal(err)
	}
	due := f.now.Add(3 * time.Hour)
	if _, err := a.DB.Collection("tasks").UpdateByID(ctx, id, bson.M{"$set": bson.M{"deadline": due}}); err != nil {
		t.Fatal(err)
	}
	callback(t, a, f.queue[0])
	if len(f.queue) != 2 || !f.queue[1].At.Equal(due) || f.calls["deleteMessages"] != 0 {
		t.Fatal("rescheduled deadline dropped", f.queue)
	}
	f.now = due
	callback(t, a, f.queue[0])
	if f.calls["deleteMessages"] != 0 {
		t.Fatal("retired generation")
	}
	tick(t, a, f, 1)
	if f.calls["deleteMessages"] != 1 {
		t.Fatal(f.calls)
	}
	for _, expired := range []bool{true, false} {
		e := Event{ID: fmt.Sprint(expired), Status: "processing", Owner: "old", Generation: 1, Active: true, Next: f.now.Add(lease)}
		if expired {
			e.Next = f.now.Add(-time.Millisecond)
		}
		current := e
		if !expired {
			current.Owner = "replacement"
		}
		if _, err := a.events().InsertOne(ctx, current); err != nil {
			t.Fatal(err)
		}
		run := attempt{App: a, ev: e, ctx: ctx, seen: map[string]int{}, budget: time.Now().Add(time.Second)}
		func() {
			defer func() {
				if recover() != stop || !errors.Is(run.fault, lost) {
					t.Fatal("missing ownership guard", run.fault)
				}
			}()
			run.call(ctx, "sendMessage", nil, func() (json.RawMessage, error) { t.Fatal("stale send"); return nil, nil })
		}()
		if err := run.finish("completed"); !errors.Is(err, lost) {
			t.Fatal("stale commit", err)
		}
	}
}

func TestReleaseMigrationPauseRestore(t *testing.T) {
	a, f := setup(t)
	ctx := t.Context()
	put(t, a, "files", bson.M{"key": "Abc1234", "chat": -123, "id": "11,12"})
	put(t, a, "tasks", bson.M{"status": "pending", "deadline": f.now, "user_id": 42, "message_ids": bson.A{77, 78}})
	for range 2 {
		if err := a.schema(ctx, a.DB); err != nil {
			t.Fatal(err)
		}
		if err := a.Operate(ctx, "recover"); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.queue) != 1 {
		t.Fatal(f.queue)
	}
	update(t, a, 1, start)
	if f.calls["copyMessage"] != 2 {
		t.Fatal(f.calls)
	}
	change := func(values bson.M) {
		if _, err := a.DB.Collection("wh_meta").UpdateByID(ctx, "binding", bson.M{"$set": values}); err != nil {
			t.Fatal(err)
		}
	}
	change(bson.M{"enabled": false})
	if ticketStatus(a, f.queue[0]) != 503 || request(a, "telegram", "POST", fixtureMessage(2, start), a.Secret) != 503 {
		t.Fatal("paused ingress")
	}
	change(bson.M{"enabled": true, "epoch": "new"})
	b := cold(a)
	b.Epoch = "new"
	if ticketStatus(a, f.queue[0]) != 503 || ticketStatus(b, f.queue[0]) != 400 {
		t.Fatal("stale deployment")
	}
	assertCount(t, a, "tasks", bson.M{"status": "pending"}, 1)
	f.now = f.now.Add(12 * time.Minute)
	if err := b.Operate(ctx, "recover"); err != nil {
		t.Fatal(err)
	}
	tick(t, b, f, 1)
	assertCount(t, b, "tasks", bson.M{"status": "done"}, 1)
	assertCount(t, b, "files", bson.M{"key": "Abc1234", "id": "11,12"}, 1)
	if f.calls["deleteMessages"] != 1 {
		t.Fatal(f.calls)
	}
}

func TestReleaseTwoBots(t *testing.T) {
	a, f := setup(t)
	b := cold(a)
	cfg := *a.Config
	cfg.BotToken = "102:dummy"
	cfg.MongoDBDBName = "fixture_" + bson.NewObjectID().Hex()
	b.Config = &cfg
	b.ID = 102
	b.DB = nil
	if err := b.Connect(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer b.DB.Client().Disconnect(context.Background())
	defer b.DB.Drop(context.Background())
	f.flood = "sendMessage"
	f.seconds = 86400
	update(t, a, 7, "/file")
	update(t, b, 7, "/file")
	if ticketStatus(b, f.queue[0]) != 400 {
		t.Fatal("foreign ticket")
	}
	assertCount(t, a, "wh_events", bson.M{"status": "retryable"}, 1)
	assertCount(t, b, "wh_events", bson.M{"status": "completed"}, 1)
	assertCount(t, b, "service_locks", bson.M{"outgoing": bson.M{"$exists": true}}, 0)
	tick(t, a, f, 0)
	assertCount(t, a, "wh_events", bson.M{"status": "completed"}, 1)
}

func TestReleaseConcurrentSettings(t *testing.T) {
	a, f := setup(t)
	a.Config.OwnerIDs = []int64{42, 43}
	update(t, a, 1, "/set_auto_delete on")
	update(t, a, 2, "/set_after_delete on")
	parallelRequests(t, 2, func(i int) int {
		text := []string{"/set_auto_delete off", "/set_after_delete on"}[i]
		return request(cold(a), "telegram", "POST", memberMessage(3+i, 42+i, text), a.Secret)
	})
	for i := 0; i < len(f.queue) && i < 6; i++ {
		tick(t, a, f, i)
	}
	assertCount(t, a, "settings", bson.M{"key": bson.M{"$in": bson.A{"auto_delete", "after_delete"}}, "enabled": false}, 2)
	assertCount(t, a, "wh_events", bson.M{"active": true}, 0)
}

func TestReleaseBroadcastCancelInFlight(t *testing.T) {
	a, f := setup(t)
	put(t, a, "users", bson.M{"id": "111,112,113"})
	put(t, a, "files", bson.M{"key": "Abc1234", "id": "5"})
	put(t, a, "broadcast_drafts", bson.M{"status": "queued", "admin_id": 42, "chat_id": 42, "message_id": 99})
	if err := a.bridge(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	started, release := make(chan struct{}), make(chan struct{})
	original := a.Client.Client.Transport
	a.Client.Client.Transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/copyMessage") {
			select {
			case <-started:
			default:
				close(started)
				<-release
			}
		}
		return original.RoundTrip(r)
	})
	done := make(chan int, 1)
	w := f.queue[0]
	go func() { done <- ticketStatus(a, w) }()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		close(release)
		<-done
		t.Fatal("no reservation")
	}
	c := request(cold(a), "telegram", "POST", memberMessage(22, 400, start), a.Secret)
	cancelled, err := handlers.CancelBroadcast(t.Context(), a.DB, 42)
	close(release)
	if result := <-done; result != 204 || !cancelled || err != nil || c != 204 {
		t.Fatal(result, c, cancelled, err)
	}
	callback(t, a, w)
	if f.calls["copyMessage"] != 2 {
		t.Fatal("new delivery after cancel", f.calls)
	}
	assertCount(t, a, "broadcast_jobs", bson.M{"status": "cancelled"}, 1)
}

func TestReleaseProviderOrigin(t *testing.T) {
	calls := 0
	defer services.SubstituteProvider(fakeTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "bit.ly.invalid:8443" || r.URL.Scheme != "https" {
			t.Fatal("unapproved fallback host")
		}
		return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader("fixture-secret"))}, nil
	}))()
	_, err := services.ShortenURL(t.Context(), "https://bit.ly.invalid:8443/custom", "fixture-secret", "https://example.org")
	if err == nil || calls != 3 || strings.Contains(err.Error(), "fixture-secret") {
		t.Fatal(calls, err)
	}
}

// Each child gets only loopback fixture addresses and synthetic credentials.
func TestReleaseProcessRestart(t *testing.T) {
	if name := os.Getenv("FIXTURE_RESTART_DB"); name != "" {
		if !strings.HasPrefix(name, "fixture_") || len(name) != 32 {
			t.Fatal("bad fixture")
		}
		if _, err := bson.ObjectIDFromHex(name[8:]); err != nil {
			t.Fatal(err)
		}
		target := os.Getenv("FIXTURE_RESTART_URL")
		if !strings.HasPrefix(target, "http://127.0.0.1:") || strings.Trim(target[len("http://127.0.0.1:"):], "0123456789") != "" {
			t.Fatal("bad address")
		}
		cl := services.NewNoPreviewBotClient().BaseBotClient
		cl.DefaultRequestOpts = &gotgbot.RequestOpts{APIURL: target}
		source := int64(-101)
		a := &App{ID: 101, Config: &config.Settings{SourceChannelID: &source, BotToken: "101:dummy", OwnerIDs: []int64{42}, MongoDBURI: "mongodb://127.0.0.1:27099/?replicaSet=local", MongoDBDBName: name}, Secret: "secret", Epoch: "test", Now: time.Now, Client: cl, Queue: &fake{}}
		switch os.Getenv("FIXTURE_STEP") {
		case "prompt":
			update(t, a, 1, "/set_auto_delete_time")
		case "input":
			update(t, a, 2, "15")
		case "copy":
			update(t, a, 3, start)
		}
		return
	}
	a, f := setup(t)
	put(t, a, "files", bson.M{"key": "Abc1234", "id": "5"})
	for _, step := range []string{"prompt", "input", "copy", "copy"} {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestReleaseProcessRestart$")
		cmd.Env = []string{"FIXTURE_RESTART_DB=" + a.Config.MongoDBDBName, "FIXTURE_RESTART_URL=" + a.Client.DefaultRequestOpts.APIURL, "FIXTURE_STEP=" + step, "GORACE=atexit_sleep_ms=0", "GOMAXPROCS=4"}
		began := time.Now()
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
		t.Logf("new process %s including startup+exit %v", step, time.Since(began))
	}
	assertCount(t, a, "settings", bson.M{"key": "auto_delete", "minutes": 15}, 1)
	assertCount(t, a, "wh_events", bson.M{"status": "completed"}, 3)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.calls["copyMessage"] != 1 {
		t.Fatal(f.calls)
	}
}

func TestReleaseAnimeOwners(t *testing.T) {
	a, f := setup(t)
	a.Config.OwnerIDs = []int64{42, 43}
	put(t, a, "settings", bson.M{"key": "anime_links_channel", "channel": "bot:101", "chat_id": -345})
	for i, uid := range []int{42, 43} {
		n := 10*i + 1
		for j, payload := range [][]byte{memberMessage(n, uid, "/anime"), []byte(strings.Replace(string(memberMessage(n+1, uid, "")), `"text":""`, episode, 1))} {
			if request(a, "telegram", "POST", payload, a.Secret) != 204 {
				t.Fatal(uid, j)
			}
		}
		panel := 100 + f.calls["sendMessage"]
		raw := fmt.Sprintf(`{"update_id":%d,"callback_query":{"id":"q%d","from":{"id":%d,"first_name":"Test"},"message":{"chat":{"id":%d,"type":"private"},"message_id":%d,"date":1000},"data":"anime:generate"}}`, n+2, n, uid, uid, panel)
		if request(a, "telegram", "POST", []byte(raw), a.Secret) != 204 {
			t.Fatal(uid)
		}
	}
	if len(f.queue) != 2 {
		t.Fatal(f.queue)
	}
	f.now = f.queue[1].At
	began := time.Now()
	parallelRequests(t, 2, func(i int) int { return ticketStatus(a, f.queue[i]) })
	t.Logf("two concurrent generation callbacks %v", time.Since(began))
	assertCount(t, a, "anime_link_deliveries", bson.M{"state": "sent"}, 2)
	if f.calls["copyMessage"] != 2 {
		t.Fatal(f.calls)
	}
}

func TestReleaseOrderedPrompt(t *testing.T) {
	a, f := setup(t)
	for i, text := range []string{"/set_auto_delete_time", "15", "/set_auto_delete on"} {
		if _, err := a.insert(t.Context(), Event{ID: fmt.Sprintf("101:u:%d", i+1), Kind: "update", Due: f.now, User: 42, Actor: "101:42", Order: int64(i + 1), Raw: fixtureMessage(i+1, text)}); err != nil {
			t.Fatal(err)
		}
	}
	parallelRequests(t, 3, func(i int) int {
		return request(cold(a), "telegram", "POST", fixtureMessage(3-i, "ignored duplicate payload"), a.Secret)
	})
	for i := 0; i < len(f.queue) && i < 15; i++ {
		tick(t, a, f, i)
	}
	assertCount(t, a, "settings", bson.M{"key": "auto_delete", "enabled": true, "minutes": 15}, 1)
	assertCount(t, a, "wh_events", bson.M{"status": "completed"}, 3)
}

func TestReleaseRetiredPanel(t *testing.T) {
	a, _ := setup(t)
	update(t, a, 1, "/settings")
	update(t, a, 2, "/settings")
	click(t, a, 3, 101, "settings:auto_toggle")
	assertCount(t, a, "settings", bson.M{"key": "auto_delete"}, 0)
	click(t, a, 4, 102, "settings:auto_toggle")
	assertCount(t, a, "settings", bson.M{"key": "auto_delete", "enabled": true}, 1)
}
