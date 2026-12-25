package handlers

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/ahirwarjay15/bot-go/internal/config"
	"github.com/ahirwarjay15/bot-go/internal/database"
	"github.com/ahirwarjay15/bot-go/internal/services"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func eligibleBroadcastRecipientFilter(jobID any, currentTime time.Time) bson.M {
	return bson.M{
		"job_id": jobID,
		"status": "pending",
		"$or": bson.A{
			bson.M{"retry_at": bson.M{"$exists": false}},
			bson.M{"retry_at": bson.M{"$lte": currentTime}},
		},
	}
}

func broadcastRetryWaitDuration(retryAt any, currentTime time.Time) time.Duration {
	var deadline time.Time
	switch value := retryAt.(type) {
	case bson.DateTime:
		deadline = value.Time()
	case time.Time:
		deadline = value
	default:
		return 100 * time.Millisecond
	}
	wait := deadline.Sub(currentTime)
	if wait < 100*time.Millisecond {
		return 100 * time.Millisecond
	}
	return wait
}

func broadcastToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func FormatBroadcastReport(counts map[string]int64) string {
	statuses := []string{"sent", "failed", "blocked", "unknown", "skipped_banned"}
	norm := make(map[string]int64, len(statuses))
	var total int64
	for _, s := range statuses {
		v := counts[s]
		if v < 0 {
			v = 0
		}
		norm[s] = v
		total += v
	}
	return fmt.Sprintf(
		"<b><u>BROADCAST REPORT</u></b>\n\n<i>Recipients processed: %d\n"+
			"Sent successfully: %d\n"+
			"Failed: %d\n"+
			"Blocked/unreachable in this broadcast: %d\n"+
			"Delivery unknown: %d\n"+
			"Skipped (banned during broadcast): %d</i>",
		total, norm["sent"], norm["failed"], norm["blocked"], norm["unknown"], norm["skipped_banned"],
	)
}

func BroadcastConfirmationKeyboard(draftKey string) *gotgbot.InlineKeyboardMarkup {
	return &gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{{
			{Text: "ᴄᴏɴꜰɪʀᴍ", CallbackData: "broadcast:yes:" + draftKey},
			{Text: "ᴄᴀɴᴄᴇʟ", CallbackData: "broadcast:no:" + draftKey},
		}},
	}
}

func HandleRemoveBotPinServiceMessage(b *gotgbot.Bot, ctx *ext.Context) error {
	msg := ctx.EffectiveMessage
	if b == nil || msg == nil || msg.PinnedMessage == nil {
		return nil
	}

	pinned := MaybeInaccessibleToMessage(msg.PinnedMessage)
	if pinned == nil {
		slog.Warn("Pin service message has no accessible pinned message",
			"chat_id", msg.Chat.Id, "service_message_id", msg.MessageId)
		return nil
	}
	if pinned.From == nil {
		slog.Warn("Pinned message has no sender; cannot verify bot ownership",
			"chat_id", msg.Chat.Id, "service_message_id", msg.MessageId,
			"pinned_message_id", pinned.MessageId, "sender_chat", pinned.SenderChat)
		return nil
	}

	// Resolve the same bot identity used by the Python implementation (getMe),
	// and retain the token-derived ID as a fallback if Telegram is temporarily unavailable.
	botID := b.Id
	botUser, identityErr := services.GetBotIdentity(b)
	if identityErr == nil && botUser != nil && botUser.Id != 0 {
		botID = botUser.Id
	} else if identityErr != nil {
		slog.Warn("Could not resolve bot identity while handling pin notice",
			"chat_id", msg.Chat.Id, "service_message_id", msg.MessageId,
			"bot_id", b.Id, "err", identityErr)
	}
	if botID == 0 || pinned.From.Id != botID {
		slog.Info("Keeping pin service message because pinned sender is not this bot",
			"chat_id", msg.Chat.Id, "service_message_id", msg.MessageId,
			"pinned_message_id", pinned.MessageId, "pinned_sender_id", pinned.From.Id,
			"bot_id", botID)
		return nil
	}

	// Delete the Telegram service notification, not the actual pinned message.
	if _, deleteErr := b.DeleteMessage(msg.Chat.Id, msg.MessageId, nil); deleteErr != nil {
		slog.Warn("Could not remove bot pin service message",
			"chat_id", msg.Chat.Id, "message_id", msg.MessageId, "err", deleteErr)
	} else {
		slog.Info("Removed bot pin service message",
			"chat_id", msg.Chat.Id, "service_message_id", msg.MessageId,
			"pinned_message_id", pinned.MessageId)
	}
	return nil
}
func HandleBroadcastCommand(b *gotgbot.Bot, ctx *ext.Context, settings *config.Settings, db *database.Database) error {
	msg := ctx.EffectiveMessage
	if msg == nil || msg.From == nil {
		return nil
	}
	bg := services.RequestContext(b)
	if !services.IsOwner(msg.From.Id, settings) {
		return nil
	}
	if msg.ReplyToMessage == nil {
		_, _ = b.SendMessage(msg.Chat.Id, "<i>Reply to the message you want to broadcast, then send /broadcast.</i>", &gotgbot.SendMessageOpts{ParseMode: "HTML"})
		return nil
	}
	adminID := msg.From.Id
	var active bson.M
	scope := services.Scope(bg)
	err := db.DB.Collection("broadcast_drafts").FindOne(bg, bson.M{
		"admin_id": adminID, "status": bson.M{"$in": bson.A{"draft", "queued", "running"}},
	}).Decode(&active)
	if err != nil && err != mongo.ErrNoDocuments {
		return err
	}
	resume := err == nil && scope != "" && active["event"] == scope && active["status"] == "draft"
	if err == nil && !resume {
		_, err = b.SendMessage(msg.Chat.Id, "<i>You already have a pending broadcast draft or an active broadcast. Finish it before starting another.</i>", &gotgbot.SendMessageOpts{ParseMode: "HTML"})
		return err
	}

	source := msg.ReplyToMessage
	cmdWord := ""
	if fields := strings.Fields(msg.Text); len(fields) > 0 {
		cmdWord = strings.ToLower(strings.TrimPrefix(strings.SplitN(fields[0], "@", 2)[0], "/"))
	}
	pinAfterSend := services.CanonicalCommand(cmdWord) == "pin_broadcast"
	recipients, countErr := database.CountActiveUsers(bg, db.DB)
	if countErr != nil {
		return countErr
	}

	var markupData any
	if source.ReplyMarkup != nil {
		if raw, err := json.Marshal(source.ReplyMarkup); err == nil {
			var m bson.M
			if json.Unmarshal(raw, &m) == nil {
				markupData = m
			}
		}
	}

	draftKey := broadcastToken(8)
	if resume {
		draftKey, _ = active["draft_key"].(string)
		recipients, _ = database.ToInt64(active["recipient_count"])
	} else {
		_, err = db.DB.Collection("broadcast_drafts").UpdateOne(
			bg,
			bson.M{"admin_id": adminID, "status": bson.M{"$nin": bson.A{"draft", "queued", "running"}}},
			bson.M{"$set": bson.M{
				"admin_id":       adminID,
				"chat_id":        source.Chat.Id,
				"message_id":     source.MessageId,
				"reply_markup":   markupData,
				"pin_after_send": pinAfterSend,
				"created_at":     time.Now().UTC(),
				"draft_key":      draftKey, "event": scope, "recipient_count": recipients,
				"status": "draft",
			}},
			options.UpdateOne().SetUpsert(true),
		)
		if err != nil {
			_, _ = b.SendMessage(msg.Chat.Id, "<i>Could not create the broadcast draft. Please try again.</i>", &gotgbot.SendMessageOpts{ParseMode: "HTML"})
			return nil
		}

	}
	action := "broadcast"
	if pinAfterSend {
		action = "broadcast and pin"
	}
	text := fmt.Sprintf("<b><u>BROADCAST CONFIRMATION</u></b>\n\n<i>Review the message before sending it to users.\nAction: %s\nRecipients: %d</i>", action, recipients)
	_, err = b.SendMessage(msg.Chat.Id, text, &gotgbot.SendMessageOpts{
		ParseMode:   "HTML",
		ReplyMarkup: BroadcastConfirmationKeyboard(draftKey),
	})
	if err != nil {
		_, _ = db.DB.Collection("broadcast_drafts").DeleteOne(bg, bson.M{"admin_id": adminID, "draft_key": draftKey, "status": "draft"})
		return err
	}
	_, err = db.DB.Collection("broadcast_drafts").UpdateOne(bg, bson.M{"admin_id": adminID, "draft_key": draftKey, "status": "draft"}, bson.M{"$set": bson.M{"presented_at": time.Now().UTC()}})
	return err
}

func retryFailedBroadcastKeyboard(jobID any) *gotgbot.InlineKeyboardMarkup {
	id := fmt.Sprint(jobID)
	if objectID, ok := jobID.(bson.ObjectID); ok {
		id = objectID.Hex()
	}
	return &gotgbot.InlineKeyboardMarkup{InlineKeyboard: [][]gotgbot.InlineKeyboardButton{{
		{Text: "ʀᴇᴛʀʏ ғᴀɪʟᴇᴅ ᴜsᴇʀs", CallbackData: "broadcast:retryfailed:" + id},
	}}}
}

func mergeBroadcastCounts(previous, current map[string]int64) map[string]int64 {
	out := make(map[string]int64, 5)
	for _, status := range []string{"sent", "failed", "blocked", "unknown", "skipped_banned"} {
		out[status] = previous[status] + current[status]
	}
	if len(previous) > 0 {
		out["failed"] = current["failed"]
	}
	return out
}

func HandleBroadcastCallback(b *gotgbot.Bot, ctx *ext.Context, settings *config.Settings, db *database.Database) error {
	q := ctx.CallbackQuery
	if q == nil {
		return nil
	}
	bg := services.RequestContext(b)
	if !services.IsOwner(q.From.Id, settings) {
		_, _ = q.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "Not authorized.", ShowAlert: true})
		return nil
	}
	parts := strings.Split(q.Data, ":")
	action := ""
	draftKey := ""
	if len(parts) > 1 {
		action = parts[1]
	}
	if len(parts) > 2 {
		draftKey = parts[2]
	}
	if len(parts) != 3 || draftKey == "" || (action != "yes" && action != "no" && action != "back" && action != "retryfailed") {
		_, _ = q.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "Invalid broadcast action.", ShowAlert: true})
		return nil
	}
	adminID := q.From.Id
	var qMsg *gotgbot.Message
	if q.Message != nil {
		qMsg = MaybeInaccessibleToMessage(q.Message)
	}

	if action == "retryfailed" {
		jobID, err := bson.ObjectIDFromHex(draftKey)
		if err != nil {
			_, _ = q.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "Invalid retry request.", ShowAlert: true})
			return nil
		}
		res, err := db.DB.Collection("broadcast_jobs").UpdateOne(bg, bson.M{"_id": jobID, "admin_id": adminID, "status": "retryable"}, bson.M{"$set": bson.M{"status": "retry_requested", "retry_started_at": time.Now().UTC(), "retry_key": bson.NewObjectID().Hex()}})
		if err != nil || res.ModifiedCount != 1 {
			_, _ = q.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "No retry could be confirmed.", ShowAlert: true})
			return err
		}
		_, _ = q.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "✨ Retry queued for failed recipients."})
		return nil
	}

	if action == "no" || action == "back" {
		res, err := db.DB.Collection("broadcast_drafts").DeleteOne(bg, bson.M{
			"admin_id":  adminID,
			"status":    "draft",
			"draft_key": draftKey,
		})
		if err != nil {
			return err
		}
		if res == nil || res.DeletedCount == 0 {
			_, _ = q.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "This broadcast draft is no longer active.", ShowAlert: true})
			return nil
		}
		_, _ = q.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "Broadcast cancelled."})
		if qMsg != nil {
			txt := "<i>Broadcast cancelled.</i>"
			if action == "back" {
				txt = "<i>Back. Draft cancelled.</i>"
			}
			_, _, _ = editMessageText(b, txt, &gotgbot.EditMessageTextOpts{
				ChatId:    qMsg.Chat.Id,
				MessageId: qMsg.MessageId,
				ParseMode: "HTML",
			})
		}
		return nil
	}

	reportChatID := adminID
	var reportMsgID any
	if qMsg != nil {
		reportChatID = qMsg.Chat.Id
		reportMsgID = qMsg.MessageId
	}

	var draft bson.M
	err := db.DB.Collection("broadcast_drafts").FindOneAndUpdate(
		bg,
		bson.M{"admin_id": adminID, "status": "draft", "draft_key": draftKey},
		bson.M{"$set": bson.M{
			"status":            "queued",
			"queued_at":         time.Now().UTC(),
			"report_chat_id":    reportChatID,
			"report_message_id": reportMsgID,
		}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&draft)
	if err != nil {
		if err != mongo.ErrNoDocuments {
			return err
		}
		_, _ = q.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "No pending broadcast draft, or it has already been queued.", ShowAlert: true})
		return nil
	}

	// The worker materializes the queued draft idempotently. A second job
	// upsert here could recreate a job after a fast worker already finished.
	_, _ = q.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "✨ Broadcast queued."})
	return nil
}

func deliverBroadcastRecipient(ctx context.Context, bot *gotgbot.Bot, db *mongo.Database, job, recipient bson.M) error {
	uid, _ := database.ToInt64(recipient["user_id"])
	srcChatID, _ := database.ToInt64(job["source_chat_id"])
	srcMsgID, _ := database.ToInt64(job["source_message_id"])

	opts := &gotgbot.CopyMessageOpts{}
	if rmRaw := job["reply_markup"]; rmRaw != nil {
		if raw, err := database.BSONToJSON(rmRaw); err == nil {
			var kb gotgbot.InlineKeyboardMarkup
			if json.Unmarshal(raw, &kb) == nil && len(kb.InlineKeyboard) > 0 {
				opts.ReplyMarkup = &kb
			}
		}
	}

	coll := db.Collection("broadcast_recipients")
	filter := bson.M{"_id": recipient["_id"], "status": "sending"}
	checkpoint := func(fields bson.M) error {
		res, err := coll.UpdateOne(ctx, filter, bson.M{"$set": fields})
		if err != nil {
			return err
		}
		if res.MatchedCount != 1 {
			return errors.New("lost recipient claim")
		}
		return nil
	}
	mid, _ := database.ToInt64(recipient["copied_id"])
	if mid == 0 {
		if blocked, e := database.Banned(ctx, db, uid); e != nil {
			return e
		} else if blocked {
			return checkpoint(bson.M{"status": "skipped_banned", "finished_at": time.Now().UTC()})
		}
		copied, err := bot.CopyMessageWithContext(services.DurableRetry(ctx), uid, srcChatID, srcMsgID, opts)
		if err != nil {
			if seconds, limited := services.RetryAfterSeconds(err); limited {
				return checkpoint(deferredRecipient(seconds))
			}
			return checkpoint(bson.M{"status": broadcastFailureStatus(err), "error": fmt.Sprintf("%T", err), "finished_at": time.Now().UTC()})
		}
		if copied == nil || copied.MessageId <= 0 {
			return checkpoint(bson.M{"status": "unknown"})
		}
		mid = copied.MessageId
		if pin, _ := job["pin_after_send"].(bool); !pin {
			return checkpoint(bson.M{"status": "sent", "copied_id": mid, "finished_at": time.Now().UTC()})
		}
		if err := checkpoint(bson.M{"copied_id": mid}); err != nil {
			return err
		}
	}
	pinned, err := bot.PinChatMessageWithContext(services.DurableRetry(ctx), uid, mid, &gotgbot.PinChatMessageOpts{DisableNotification: true})
	if seconds, limited := services.RetryAfterSeconds(err); limited {
		return checkpoint(deferredRecipient(seconds))
	}
	outcome := "pinned"
	if err != nil || !pinned {
		outcome = "unconfirmed"
		if services.IsTelegramAPIError(err) {
			outcome = "failed"
		}
	}
	return checkpoint(bson.M{"status": "sent", "pin_status": outcome, "finished_at": time.Now().UTC()})
}

func deferredRecipient(seconds int64) bson.M {
	return bson.M{"status": "pending", "retry_at": time.Now().UTC().Add(time.Duration(seconds)*time.Second + time.Millisecond)}
}

func broadcastFailureStatus(err error) string {
	var tg *gotgbot.TelegramError
	if services.IsTelegramForbidden(err) {
		return "blocked"
	}
	if errors.As(err, &tg) && tg.Code >= 400 && tg.Code < 500 && tg.Code != 429 {
		return "failed"
	}
	return "unknown"
}

// MaterializeBroadcast creates a single job even if the confirmation callback
// races a recovery pass. Draft deletion is deferred until reporting.
func MaterializeBroadcast(ctx context.Context, db *mongo.Database, draft bson.M) (bson.M, error) {
	var row bson.M
	pinAfter, _ := draft["pin_after_send"].(bool)
	reportChat := draft["report_chat_id"]
	if reportChat == nil {
		reportChat = draft["admin_id"]
	}
	createdAt := draft["queued_at"]
	if createdAt == nil {
		createdAt = draft["created_at"]
	}
	if createdAt == nil {
		createdAt = time.Now().UTC()
	}
	err := db.Collection("broadcast_jobs").FindOneAndUpdate(
		ctx,
		bson.M{"draft_id": draft["_id"]},
		bson.M{"$setOnInsert": bson.M{
			"draft_id":          draft["_id"],
			"admin_id":          draft["admin_id"],
			"source_chat_id":    draft["chat_id"],
			"source_message_id": draft["message_id"],
			"reply_markup":      draft["reply_markup"],
			"pin_after_send":    pinAfter,
			"report_chat_id":    reportChat,
			"report_message_id": draft["report_message_id"],
			"status":            "preparing",
			"created_at":        createdAt,
			"recipients_loaded": false,
		}},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&row)
	return row, err
}
func reportBroadcast(ctx context.Context, bot *gotgbot.Bot, db *mongo.Database, job bson.M) error {
	jobID := job["_id"]
	counts := make(map[string]int64, 5)
	for _, st := range []string{"sent", "failed", "blocked", "unknown", "skipped_banned"} {
		c, err := db.Collection("broadcast_recipients").CountDocuments(ctx, bson.M{"job_id": jobID, "status": st})
		if err != nil {
			return err
		}
		counts[st] = c
	}
	previous := make(map[string]int64)
	if raw, ok := database.AsMap(job["previous_counts"]); ok {
		for key, value := range raw {
			if count, valid := database.ToInt64(value); valid {
				previous[key] = count
			}
		}
	}
	combined := mergeBroadcastCounts(previous, counts)
	report := FormatBroadcastReport(combined)
	if pin, _ := job["pin_after_send"].(bool); pin {
		failures, err := db.Collection("broadcast_recipients").CountDocuments(ctx, bson.M{"job_id": jobID, "pin_status": bson.M{"$in": bson.A{"failed", "unconfirmed"}}})
		if err != nil {
			return err
		}
		report += fmt.Sprintf("\n<i>Pins failed or unconfirmed: %d</i>", failures)
	}
	var reportErr error
	reportChatID, _ := database.ToInt64(job["report_chat_id"])
	reportMsgID, hasMsgID := database.ToInt64(job["report_message_id"])
	var retryMarkup *gotgbot.InlineKeyboardMarkup
	if counts["failed"] > 0 {
		retryMarkup = retryFailedBroadcastKeyboard(jobID)
	}
	if hasMsgID && reportMsgID > 0 {
		opts := &gotgbot.EditMessageTextOpts{ChatId: reportChatID, MessageId: reportMsgID, ParseMode: "HTML"}
		if retryMarkup != nil {
			opts.ReplyMarkup = *retryMarkup
		}
		_, _, reportErr = editMessageTextWithContext(ctx, bot, report, opts)
	} else if reportChatID != 0 {
		opts := &gotgbot.SendMessageOpts{ParseMode: "HTML"}
		if retryMarkup != nil {
			opts.ReplyMarkup = retryMarkup
		}
		_, reportErr = bot.SendMessageWithContext(ctx, reportChatID, report, opts)
	}

	// Keep recipient records for retries and unresolved outcomes. Do not
	// roll these totals into previous_counts again on the next attempt.
	status := "completed"
	if combined["unknown"] > 0 {
		status = "review"
	}
	if counts["failed"] > 0 {
		status = "retryable"
	}
	if reportErr != nil && !(services.IsTelegramBadRequest(reportErr) && strings.Contains(strings.ToLower(reportErr.Error()), "message is not modified")) {
		slog.Warn("Broadcast report unconfirmed", "err", reportErr)
		status = "report_unconfirmed"
	}
	if _, err := db.Collection("broadcast_drafts").DeleteOne(ctx, bson.M{"_id": job["draft_id"]}); err != nil {
		return err
	}
	if _, err := db.Collection("broadcast_jobs").UpdateOne(ctx, bson.M{"_id": jobID, "status": "processing"}, bson.M{"$set": bson.M{"status": status, "counts": combined, "failed_count": counts["failed"], "last_reported_at": time.Now().UTC()}}); err != nil {
		return err
	}

	return nil
}

// Read one compact user bucket at a time and expand at most 250 recipients.
// A lost checkpoint repeats only idempotent set-on-insert operations.
func expandPage(ctx context.Context, db *mongo.Database, job bson.M) (bool, error) {
	offset, _ := database.ToInt64(job["offset"])
	filter := bson.M{}
	if last, ok := job["bucket"]; ok {
		filter["_id"] = bson.M{"$gte": last}
		if offset == 0 {
			filter["_id"] = bson.M{"$gt": last}
		}
	}
	var row struct {
		ID  any    `bson:"_id"`
		IDs string `bson:"id"`
	}
	err := db.Collection("users").FindOne(ctx, filter, options.FindOne().SetSort(bson.D{{Key: "_id", Value: 1}}).SetProjection(bson.M{"id": 1})).Decode(&row)
	jobs := db.Collection("broadcast_jobs")
	if err == mongo.ErrNoDocuments {
		_, err = jobs.UpdateOne(ctx, bson.M{"_id": job["_id"], "status": "processing"}, bson.M{"$set": bson.M{"recipients_loaded": true}})
		return true, err
	}
	if err != nil {
		return false, err
	}
	if row.ID != job["bucket"] {
		offset = 0
	}
	ids := strings.Split(row.IDs, ",")
	var batch []mongo.WriteModel
	for offset < int64(len(ids)) && len(batch) < 250 {
		part := strings.TrimSpace(ids[offset])
		offset++
		if part == "" {
			continue
		}
		uid, e := strconv.ParseInt(part, 10, 64)
		if e != nil || uid <= 0 {
			return false, errors.New("invalid recipient")
		}
		batch = append(batch, mongo.NewUpdateOneModel().SetFilter(bson.M{"job_id": job["_id"], "user_id": uid}).SetUpdate(bson.M{"$setOnInsert": bson.M{"status": "pending"}}).SetUpsert(true))
	}
	if len(batch) > 0 {
		if _, err = db.Collection("broadcast_recipients").BulkWrite(ctx, batch, options.BulkWrite().SetOrdered(false)); err != nil {
			return false, err
		}
	}
	if offset >= int64(len(ids)) {
		offset = 0
	}
	job["bucket"] = row.ID
	job["offset"] = offset
	_, err = jobs.UpdateOne(ctx, bson.M{"_id": job["_id"], "status": "processing"}, bson.M{"$set": bson.M{"bucket": row.ID, "offset": offset}})
	return false, err
}

// Each job has one event per retry round. A recipient remains "sending"
// across eviction. The request journal reconciles it before further work.
func BroadcastChunk(ctx context.Context, bot *gotgbot.Bot, db *mongo.Database, id bson.ObjectID, now time.Time, cfg *config.Settings) (time.Time, error) {
	var zero time.Time
	jobs := db.Collection("broadcast_jobs")
	recipients := db.Collection("broadcast_recipients")
	key := bson.M{"_id": id, "linked": services.Scope(ctx), "status": "processing"}
	var job bson.M
	if err := jobs.FindOne(ctx, key).Decode(&job); err == mongo.ErrNoDocuments {
		return zero, nil
	} else if err != nil {
		return zero, err
	}
	admin, _ := database.ToInt64(job["admin_id"])
	if !services.IsOwner(admin, cfg) {
		return zero, errors.New("owner revoked")
	}
	if job["recipients_loaded"] != true {
		for i := 0; i < 4; i++ {
			done, err := expandPage(ctx, db, job)
			if err != nil {
				return zero, err
			}
			if done {
				break
			}
			if i == 3 {
				return now.Add(time.Second), nil
			}
		}
	}
	for i := 0; i < 20; i++ {
		if err := jobs.FindOne(ctx, key, options.FindOne().SetProjection(bson.M{"_id": 1})).Err(); err == mongo.ErrNoDocuments {
			return zero, nil
		} else if err != nil {
			return zero, err
		}
		var rec bson.M
		err := recipients.FindOne(ctx, bson.M{"job_id": id, "status": "sending"}).Decode(&rec)
		if err == mongo.ErrNoDocuments {
			err = recipients.FindOneAndUpdate(ctx, eligibleBroadcastRecipientFilter(id, now), bson.M{"$set": bson.M{"status": "sending", "attempted_at": now}, "$unset": bson.M{"retry_at": ""}}, options.FindOneAndUpdate().SetSort(bson.D{{Key: "user_id", Value: 1}})).Decode(&rec)
		}
		if err == mongo.ErrNoDocuments {
			var next struct {
				Retry time.Time `bson:"retry_at"`
			}
			e := recipients.FindOne(ctx, bson.M{"job_id": id, "status": "pending"}, options.FindOne().SetSort(bson.D{{Key: "retry_at", Value: 1}})).Decode(&next)
			if e == nil {
				return next.Retry, nil
			}
			if e != mongo.ErrNoDocuments {
				return zero, e
			}
			return zero, reportBroadcast(ctx, bot, db, job)
		}
		if err != nil {
			return zero, err
		}
		// Linearize the start of this delivery against owner cancellation.
		// Cancellation can stop subsequent reservations, not an in-flight call.
		reserved, err := jobs.UpdateOne(ctx, key, bson.M{"$set": bson.M{"last_reserved": rec["_id"]}})
		if err != nil {
			return zero, err
		}
		if reserved.MatchedCount != 1 {
			_, err = recipients.UpdateOne(ctx, bson.M{"_id": rec["_id"], "status": "sending"}, bson.M{"$set": bson.M{"status": "cancelled"}})
			return zero, err
		}
		if err = deliverBroadcastRecipient(ctx, bot, db, job, rec); err != nil {
			return zero, err
		}
		select {
		case <-ctx.Done():
			return zero, ctx.Err()
		case <-time.After(85 * time.Millisecond):
		}
	}
	return now.Add(time.Second), nil
}
func CancelBroadcast(ctx context.Context, db *mongo.Database, admin int64) (bool, error) {
	// Race cancellation against the transactional draft-to-job transition.
	draft, err := db.Collection("broadcast_drafts").DeleteOne(ctx, bson.M{"admin_id": admin, "status": bson.M{"$in": bson.A{"queued", "draft"}}})
	if err != nil || draft.DeletedCount > 0 {
		return err == nil, err
	}
	var job bson.M
	err = db.Collection("broadcast_jobs").FindOneAndUpdate(ctx, bson.M{"admin_id": admin, "status": bson.M{"$in": bson.A{"preparing", "processing", "retry_requested"}}}, bson.M{"$set": bson.M{"status": "cancelled", "cancelled_at": time.Now().UTC()}}).Decode(&job)
	if err == mongo.ErrNoDocuments {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = db.Collection("broadcast_drafts").DeleteOne(ctx, bson.M{"_id": job["draft_id"]})
	return true, err
}
