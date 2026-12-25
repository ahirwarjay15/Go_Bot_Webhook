// Command admin is an operator tool. No HTTP handler imports this package.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/ahirwarjay15/bot-go/internal/webhook"
	"go.mongodb.org/mongo-driver/v2/bson"
	"os"
	"strconv"
	"time"
)

func main() {
	if !run() {
		fmt.Fprintln(os.Stderr, "Action failed. Check environment, bot ID, active epoch and service access.")
		os.Exit(1)
	}
}
func run() bool {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "Usage: admin info|set|rollback|pause|resume|recover|menus|daily-body BOT_ID")
		return false
	}
	a, err := webhook.FromEnv()
	if err != nil || strconv.FormatInt(a.ID, 10) != os.Args[2] {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	action := os.Args[1]
	if action == "daily-body" {
		return json.NewEncoder(os.Stdout).Encode(webhook.Ticket{Bot: a.ID, Epoch: a.Epoch}) == nil
	}
	if action == "info" || action == "set" || action == "rollback" {
		b, err := gotgbot.NewBot(a.Config.BotToken, &gotgbot.BotOpts{BotClient: a.Client, DisableTokenCheck: true})
		if err != nil {
			return false
		}
		info, err := b.GetWebhookInfoWithContext(ctx, nil)
		if err != nil {
			return false
		}
		target := a.Base + "/api/telegram"
		if action == "info" {
			fmt.Printf("registered=%t matches=%t pending=%d last_error_at=%d\n", info.Url != "", info.Url == target, info.PendingUpdateCount, info.LastErrorDate)
			return true
		}
		if info.Url != "" && info.Url != target {
			return false
		}
		if action == "rollback" {
			ok, e := b.DeleteWebhookWithContext(ctx, &gotgbot.DeleteWebhookOpts{DropPendingUpdates: false})
			return e == nil && ok
		}
		if a.Connect(ctx) != nil || !a.Active(ctx) {
			return false
		}
		ok, e := b.SetWebhookWithContext(ctx, target, &gotgbot.SetWebhookOpts{SecretToken: a.Secret, MaxConnections: 4, AllowedUpdates: []string{"message", "callback_query", "chat_member", "chat_join_request"}, DropPendingUpdates: false})
		return e == nil && ok
	}
	if a.Connect(ctx) != nil {
		return false
	}
	switch action {
	case "pause", "resume":
		r, e := a.DB.Collection("wh_meta").UpdateOne(ctx, bson.M{"_id": "binding", "bot": a.ID, "epoch": a.Epoch}, bson.M{"$set": bson.M{"enabled": action == "resume"}})
		return e == nil && r.MatchedCount == 1
	case "recover", "menus":
		return a.Operate(ctx, action) == nil
	}
	return false
}
