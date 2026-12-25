//go:build integration

package webhook

import (
	"fmt"
	"github.com/ahirwarjay15/bot-go/internal/database"
	"github.com/ahirwarjay15/bot-go/internal/handlers"
	"github.com/ahirwarjay15/bot-go/internal/services"
	"go.mongodb.org/mongo-driver/v2/bson"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

func TestCommandSettings(t *testing.T) {
	defer services.SubstituteProvider(fakeTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "fixture.invalid" {
			t.Fatal("unexpected provider")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("https://fixture.invalid/short"))}, nil
	}))()
	type row struct {
		command, arg, key, field string
		value                    any
	}
	rows := []row{
		{"set_start", "off", "start_message", "enabled", false},
		{"set_start_text", "Welcome", "start_message", "text", "Welcome"},
		{"set_invalid", "off", "invalid_post", "enabled", false},
		{"set_invalid_text", "Oops", "invalid_post", "text", "Oops"},
		{"set_auto_delete", "on", "auto_delete", "enabled", true},
		{"set_auto_delete_time", "15", "auto_delete", "minutes", 15},
		{"set_notice", "Expiry", "auto_delete", "notice", "Expiry"},
		{"set_after_delete", "on", "after_delete", "enabled", true},
		{"set_after_delete_text", "Gone", "after_delete", "text", "Gone"},
		{"set_after_delete_button", "Restore", "after_delete", "button_text", "Restore"},
		{"set_shortener", "https://fixture.invalid dummy-token", "shortener", "enabled", true},
	}
	for _, prompt := range []bool{false, true} {
		a, f := setup(t)
		id := 0
		send := func(text string) { id++; update(t, cold(a), id, text) }
		for _, r := range rows {
			t.Run(fmt.Sprintf("%s/prompt=%v", r.command, prompt), func(t *testing.T) {
				if prompt {
					send("/" + r.command)
					if state(t, a) != handlers.StateSettingWaiting {
						t.Fatal("no prompt")
					}
					if r.command == "set_shortener" {
						send("https://fixture.invalid")
						send("dummy-token")
					} else {
						send(r.arg)
					}
				} else {
					send("/" + r.command + " " + r.arg)
				}
				assertCount(t, a, "settings", bson.M{"key": r.key, r.field: r.value}, 1)
				if state(t, a) != "" {
					t.Fatalf("stale %s", state(t, a))
				}
			})
		}
		send("/shortener https://example.org/docs")
		send("/shortener")
		if state(t, a) != handlers.StateShortenerWaitingURL {
			t.Fatal("shortener input")
		}
		send("https://example.org/test")
		count := 0
		for _, m := range f.sent("sendMessage") {
			if strings.Contains(m.Text, "fixture.invalid/short") {
				count++
			}
		}
		if count != 2 {
			t.Fatal("shortener", count)
		}
		send("/set_auto_delete_time 4")
		assertCount(t, a, "settings", bson.M{"key": "auto_delete", "minutes": 15}, 1)
		send("/set_notice")
		send("/cancel")
		if state(t, a) != "" {
			t.Fatal("cancel failed")
		}
		assertCount(t, a, "wh_events", bson.M{"status": "completed"}, int64(id))
	}
}
func TestCommandLegacyRoutes(t *testing.T) {
	a, f := setup(t)
	aliases := map[string]string{"setstart": "set_start", "setstarttext": "set_start_text", "setinvalid": "set_invalid", "setinvalidtext": "set_invalid_text", "setautodelete": "set_auto_delete", "setautodeletemin": "set_auto_delete_time", "setautodeletetime": "set_auto_delete_time", "set_auto_delete_min": "set_auto_delete_time", "set_after_delete_time": "set_auto_delete_time", "setafterdeletetime": "set_auto_delete_time", "setnotice": "set_notice", "setafterdelete": "set_after_delete", "setafterdeletetext": "set_after_delete_text", "setafterdeletebutton": "set_after_delete_button", "setshortener": "set_shortener", "addmod": "add_mod", "delmod": "del_mod", "exportfiles": "export_files", "pbroadcast": "pin_broadcast"}
	id := 0
	for alias, cmd := range aliases {
		if services.CanonicalCommand(alias) != cmd {
			t.Fatal(alias)
		}
		if strings.HasPrefix(cmd, "set_") {
			id++
			update(t, a, id, "/"+alias+"@Fixture101Bot")
			if state(t, a) != handlers.StateSettingWaiting {
				t.Fatal(alias)
			}
			id++
			update(t, a, id, "/cancel")
		}
	}
	for _, cmd := range []string{"ban", "unban", "addmod", "delmod"} {
		id++
		update(t, a, id, "/"+cmd+" 77")
		switch cmd {
		case "ban":
			assertCount(t, a, "banned_users", bson.M{"id": "77"}, 1)
		case "unban":
			assertCount(t, a, "banned_users", bson.M{"id": ""}, 1)
		case "addmod":
			assertCount(t, a, "moderators", bson.M{"user_id": 77}, 1)
		case "delmod":
			assertCount(t, a, "moderators", bson.M{}, 0)
		}
	}
	for _, cmd := range []string{"commands", "stats", "broadcast", "pin_broadcast", "export", "exportfiles", "export_files"} {
		id++
		update(t, a, id, "/"+cmd)
		if strings.HasPrefix(cmd, "export") {
			tick(t, a, f, len(f.queue)-1)
		}
	}
	if f.calls["sendDocument"] != 3 {
		t.Fatal(f.calls)
	}
	assertCount(t, a, "wh_events", bson.M{"status": "completed"}, int64(id))
}
func TestNonOwnerCommands(t *testing.T) {
	a, f := setup(t)
	a.Config.OwnerIDs = []int64{77}
	id := 0
	cmds := []string{"link_channel", "export", "export_files", "commands"}
	for _, c := range services.OwnerCommands {
		if c.Command != "start" && c.Command != "cancel" {
			cmds = append(cmds, c.Command)
		}
	}
	for _, cmd := range cmds {
		id++
		update(t, a, id, "/"+cmd+" 55")
		if strings.HasPrefix(cmd, "export") {
			tick(t, a, f, len(f.queue)-1)
		}
	}
	if len(f.calls) > 0 {
		t.Fatal(f.calls)
	}
	for _, c := range []string{"settings", "moderators", "broadcast_drafts", "files"} {
		assertCount(t, a, c, bson.M{}, 0)
	}
}
func TestCollectionRoutes(t *testing.T) {
	a, f := setup(t)
	update(t, a, 1, "/file")
	extra(t, a, 2, "", `"document":{"file_id":"dummy","file_unique_id":"one","file_name":"ep.mkv"}`)
	if state(t, a) != handlers.StateFileCollecting {
		t.Fatal("file input")
	}
	click(t, a, 3, 102, "file:generate")
	tick(t, a, f, 0)
	callback(t, a, f.queue[0])
	assertCount(t, a, "files", bson.M{}, 1)
	if f.calls["copyMessage"] != 1 {
		t.Fatal(f.calls)
	}
	update(t, cold(a), 4, "/batch")
	update(t, cold(a), 5, "https://t.me/fixture/7")
	if state(t, a) != handlers.StateBatchWaitingLast {
		t.Fatal("missing first")
	}
	update(t, cold(a), 6, "https://t.me/fixture/9")
	assertCount(t, a, "files", bson.M{"id": "7,8,9"}, 1)
	if state(t, a) != "" {
		t.Fatal("stale batch")
	}
}
func TestPanelEquivalence(t *testing.T) {
	a, _ := setup(t)
	update(t, a, 1, "/settings")
	click(t, a, 2, 101, "settings:auto_toggle")
	click(t, a, 3, 101, "settings:after_toggle")
	for _, key := range []string{"auto_delete", "after_delete"} {
		assertCount(t, a, "settings", bson.M{"key": key, "enabled": true}, 1)
	}
	update(t, a, 4, "/set_auto_delete off")
	for _, key := range []string{"auto_delete", "after_delete"} {
		assertCount(t, a, "settings", bson.M{"key": key, "enabled": false}, 1)
	}
	click(t, a, 5, 101, "settings:animation_frames")
	update(t, a, 6, "Frame")
	update(t, a, 7, "/done")
	assertCount(t, a, "settings", bson.M{"key": "animation", "frames.0": "Frame"}, 1)
}

func TestModeratorRace(t *testing.T) {
	a, _ := setup(t)
	put(t, a, "moderators", bson.M{"user_id": 1})
	put(t, a, "moderators", bson.M{"user_id": 2})
	var wg sync.WaitGroup
	for uid := int64(50); uid < 56; uid++ {
		wg.Go(func() { _ = database.AddModerator(t.Context(), a.DB, uid, "fixture") })
	}
	wg.Wait()
	assertCount(t, a, "moderators", bson.M{}, 3)
	if _, err := database.SetUserBanned(t.Context(), a.DB, 1, true); err == nil {
		t.Fatal("moderator ban")
	}
}
