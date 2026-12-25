//go:build integration

package webhook

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/ahirwarjay15/bot-go/internal/handlers"
	"go.mongodb.org/mongo-driver/v2/bson"
	"strings"
	"testing"
	"time"
)

func TestForceModesAndEvents(t *testing.T) {
	for _, mode := range []string{"normal", "join_request"} {
		t.Run(mode, func(t *testing.T) {
			a, f := setup(t)
			a.Config.OwnerIDs = []int64{88}
			f.left = true
			put(t, a, "files", bson.M{"key": "Abc1234", "id": "33"})
			put(t, a, "settings", bson.M{"key": "force_join", "enabled": true, "channels": bson.A{"-345"}, "verify_text": "Check"})
			put(t, a, "settings", bson.M{"key": "force_join_channel", "channel": "-345", "mode": mode, "username": "fixture"})
			update(t, a, 1, start)
			if f.calls["copyMessage"] != 0 || len(f.sent("sendMessage")) == 0 || !strings.Contains(f.sent("sendMessage")[len(f.sent("sendMessage"))-1].Buttons, "Check") {
				t.Fatal("gate", f.trace)
			}
			raw := `{"update_id":2,"chat_join_request":{"chat":{"id":-345,"type":"channel"},"from":{"id":42,"first_name":"Test"},"date":1000,"user_chat_id":42}}`
			raw = strings.Replace(raw, "1000", fmt.Sprint(time.Now().Unix()-2), 1)
			old := raw
			for range 2 {
				if request(cold(a), "telegram", "POST", []byte(raw), a.Secret) != 204 {
					t.Fatal("join")
				}
			}
			assertCount(t, a, "pending_join_requests", bson.M{"users.id": 42}, 1)
			data := "forcejoin:check:" + strings.TrimPrefix(start, "/start ")
			click(t, a, 3, 101, data)
			if (f.calls["copyMessage"] == 1) != (mode == "join_request") {
				t.Fatal("mode", f.trace)
			}
			raw = `{"update_id":4,"chat_member":{"chat":{"id":-345,"type":"channel"},"from":{"id":42,"first_name":"Test"},"date":1001,"old_chat_member":{"status":"left","user":{"id":42}},"new_chat_member":{"status":"member","user":{"id":42}}}}`
			raw = strings.Replace(raw, "1001", fmt.Sprint(time.Now().Unix()-1), 1)
			if request(cold(a), "telegram", "POST", []byte(raw), a.Secret) != 204 {
				t.Fatal("member")
			}
			old = strings.Replace(old, `"update_id":2`, `"update_id":10`, 1)
			if request(cold(a), "telegram", "POST", []byte(old), a.Secret) != 204 {
				t.Fatal("late request")
			}
			assertCount(t, a, "pending_join_requests", bson.M{}, 0)
			f.left = false
			click(t, a, 5, 101, data)
			if f.calls["copyMessage"] != 1 {
				t.Fatal(f.trace)
			}
		})
	}
}

const episode = `"document":{"file_id":"fixture","file_unique_id":"one","file_name":"ep.mkv"},"caption":"Episode"`

func TestAnimeForwardAndCancel(t *testing.T) {
	a, f := setup(t)
	update(t, a, 1, "/anime")
	if state(t, a) != handlers.StateAnimeChannel {
		t.Fatal("picker")
	}
	const forward = `"forward_origin":{"type":"channel","date":100,"chat":{"id":-345,"type":"channel"},"message_id":8}`
	f.denied = true
	extra(t, a, 2, "", forward)
	assertCount(t, a, "settings", bson.M{"key": "anime_links_channel"}, 0)
	f.denied = false
	extra(t, a, 3, "", forward)
	if state(t, a) != handlers.StateAnimeWaiting {
		t.Fatal("no collection", f.trace)
	}
	extra(t, a, 4, "", episode)
	click(t, a, 5, 100+f.calls["sendMessage"], "anime:generate")
	update(t, a, 6, "/cancel")
	tick(t, a, f, 0)
	assertCount(t, a, "anime_generation_sessions", bson.M{}, 0)
	if f.calls["copyMessage"] != 0 {
		t.Fatal("stale anime callback")
	}
}
func TestAnimeReviewAndResume(t *testing.T) {
	a, f := setup(t)
	put(t, a, "settings", bson.M{"key": "anime_links_channel", "channel": "bot:101", "chat_id": -345})
	update(t, a, 1, "/anime")
	extra(t, a, 2, "", episode)
	click(t, a, 3, 102, "anime:generate")
	_, err := a.DB.Collection("settings").UpdateOne(t.Context(), bson.M{"key": "anime_links_channel"}, bson.M{"$set": bson.M{"chat_id": -678}})
	if err != nil {
		t.Fatal(err)
	}
	f.uncertain = "sendMessage"
	tick(t, a, f, 0)
	f.uncertain = ""
	assertCount(t, a, "anime_link_deliveries", bson.M{"state": "sending"}, 1)
	update(t, a, 4, "/anime")
	click(t, a, 5, 100+f.calls["sendMessage"], "anime:retry")
	tick(t, a, f, 1)
	click(t, a, 6, 100+f.calls["sendMessage"], "anime:confirm_sent")
	tick(t, a, f, 2)
	assertCount(t, a, "anime_link_deliveries", bson.M{"state": "sent"}, 1)
	update(t, a, 7, "/anime")
	extra(t, a, 8, "", episode)
	click(t, a, 9, 100+f.calls["sendMessage"], "anime:generate")
	tick(t, a, f, 3)
	assertCount(t, a, "anime_link_deliveries", bson.M{"state": "sent"}, 2)
	dest := map[string]int{}
	for _, m := range f.sent("sendMessage") {
		if strings.HasPrefix(m.Chat, "-") {
			dest[m.Chat]++
			if !strings.Contains(m.Text, "Episode") || m.Buttons == "" {
				t.Fatal("link format", m)
			}
		}
	}
	if dest["-345"] != 1 || dest["-678"] != 1 {
		t.Fatal(dest)
	}
}
func TestDeliverySnapshots(t *testing.T) {
	a, f := setup(t)
	seed(t, a)
	put(t, a, "settings", bson.M{"key": "animation", "file_animation_text": "Blink"})
	put(t, a, "settings", bson.M{"key": "custom_buttons", "buttons": bson.A{bson.M{"text": "Docs", "url": "https://example.org"}}})
	update(t, a, 1, start)
	if f.calls["copyMessage"] != 2 {
		t.Fatal(f.trace)
	}
	copies := f.sent("copyMessage")
	if copies[0].Message != "5" || copies[1].Message != "6" || !strings.Contains(copies[0].Buttons, "Docs") {
		t.Fatal(copies)
	}
	for i, m := range f.trace {
		if m.Method == "copyMessage" && m.Message == "5" {
			if i < 2 || f.trace[i-2].Text != "<i>Blink</i>" || f.trace[i-1].Method != "deleteMessage" || f.trace[i-1].At.Sub(f.trace[i-2].At) < 10*time.Millisecond {
				t.Fatal("blink order", f.trace)
			}
		}
	}
	if _, err := a.DB.Collection("settings").DeleteMany(t.Context(), bson.M{}); err != nil {
		t.Fatal(err)
	}
	tick(t, a, f, 0)
	edits := f.sent("editMessageText")
	if len(edits) != 1 || edits[0].Text != "Done" || !strings.Contains(edits[0].Buttons, "afterdelete:remove") || !strings.Contains(edits[0].Buttons, "Abc1234") {
		t.Fatal(edits)
	}
	prior := f.calls["sendMessage"]
	update(t, cold(a), 2, start)
	if f.calls["copyMessage"] != 4 || f.calls["sendMessage"] != prior {
		t.Fatal("retrieval", f.calls)
	}
}
func TestBroadcastAcrossChunks(t *testing.T) {
	a, f := setup(t)
	var ids []string
	for i := 100; i < 122; i++ {
		ids = append(ids, fmt.Sprint(i))
	}
	put(t, a, "users", bson.M{"id": strings.Join(ids, ",")})
	extra(t, a, 1, "/broadcast", reply)
	var draft bson.M
	if err := a.DB.Collection("broadcast_drafts").FindOne(t.Context(), bson.M{}).Decode(&draft); err != nil {
		t.Fatal(err)
	}
	click(t, a, 2, 101, "broadcast:yes:"+draft["draft_key"].(string))
	tick(t, a, f, 0)
	if f.calls["copyMessage"] != 20 {
		t.Fatal(f.calls)
	}
	callback(t, cold(a), f.queue[0])
	f.reject = "copyMessage"
	f.code = 403
	tick(t, a, f, 1)
	assertCount(t, a, "broadcast_recipients", bson.M{"status": "sent"}, 20)
	assertCount(t, a, "broadcast_jobs", bson.M{"status": "completed", "counts.sent": 20, "counts.blocked": 2}, 1)
}
func TestClaimOrderingAndTimeout(t *testing.T) {
	a, f := setup(t)
	ctx := t.Context()
	e, err := a.insert(ctx, Event{ID: "101:u:1", Kind: "update", Due: f.now, User: 42, Actor: "101:42", Order: 1, Raw: fixtureMessage(1, "/set_auto_delete_time")})
	if err != nil {
		t.Fatal(err)
	}
	update(t, cold(a), 2, "30")
	if f.calls["sendMessage"] != 0 {
		t.Fatal("overtook prior")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err = a.run(cancelled, e.ID, e.Generation, true); err == nil {
		t.Fatal("missing timeout")
	}
	update(t, cold(a), 1, "/set_auto_delete_time")
	tick(t, a, f, 0)
	assertCount(t, a, "settings", bson.M{"minutes": 30}, 1)
	assertCount(t, a, "wh_events", bson.M{"status": "completed"}, 2)
}
func TestCrashBeforeSendReceipt(t *testing.T) {
	for _, method := range []string{"copyMessage", "sendMessage"} {
		a, _ := setup(t)
		run := func() *attempt {
			return &attempt{App: a, ctx: t.Context(), ev: Event{ID: "lost"}, seen: map[string]int{}, budget: time.Now().Add(time.Second)}
		}
		attempts := 0
		for range 2 {
			func() {
				defer func() { recover() }()
				run().call(t.Context(), method, map[string]any{"chat_id": 42}, func() (json.RawMessage, error) { attempts++; panic("response lost") })
			}()
		}
		assertCount(t, a, "wh_effects", bson.M{"state": "sending"}, 1)
		if attempts != 1 {
			t.Fatal(attempts)
		}
	}
}
