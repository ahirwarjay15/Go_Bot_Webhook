//go:build integration

package services

import (
	"context"
	"errors"
	"fmt"
	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/ahirwarjay15/bot-go/internal/database"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"log/slog"
	"strings"
	"time"
)

// RunTaskWorker watches MongoDB Change Streams for pending expiry tasks and executes bulk deletions + after-delete updates.
func RunTaskWorker(ctx context.Context, bot *gotgbot.Bot, db *mongo.Database) error {
	now := time.Now().UTC()
	// Only the lease holder runs this worker. Recover interrupted deletion
	// attempts, but never replay an unconfirmed standalone After Delete send.
	if _, err := db.Collection("tasks").UpdateMany(ctx, bson.M{"status": "processing", "after_sending": true}, bson.M{"$set": bson.M{"status": "unknown", "updated_at": now}}); err != nil {
		return err
	}
	if _, err := db.Collection("tasks").UpdateMany(ctx, bson.M{"status": "processing"}, bson.M{"$set": bson.M{"status": "pending", "deadline": now, "updated_at": now}, "$unset": bson.M{"claimed_at": ""}}); err != nil {
		return err
	}

	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"$or": bson.A{
			bson.M{"operationType": "insert", "fullDocument.status": "pending"},
			bson.M{"operationType": "replace", "fullDocument.status": "pending"},
			bson.M{"operationType": "update", "updateDescription.updatedFields.status": "pending"},
		}}}},
	}
	// Only the wake-up matters. Keep the resume token and omit document bodies.
	pipeline = append(pipeline, bson.D{{Key: "$project", Value: bson.M{"_id": 1}}})
	streamOpts := options.ChangeStream().SetMaxAwaitTime(10 * time.Minute)
	stream, err := db.Collection("tasks").Watch(ctx, pipeline, streamOpts)
	if err != nil {
		return fmt.Errorf("delivery task change stream startup failed: %w", err)
	}
	defer stream.Close(context.Background())

	wakeCh := make(chan struct{}, 1)
	streamErrCh := make(chan error, 1)
	watchCtx, cancelWatch := context.WithCancel(ctx)
	stopped := make(chan struct{})
	defer func() { cancelWatch(); <-stopped }()
	go func() {
		defer close(stopped)
		for stream.Next(watchCtx) {
			select {
			case wakeCh <- struct{}{}:
			default:
			}
		}
		if err := stream.Err(); err != nil {
			streamErrCh <- err
		} else {
			streamErrCh <- errors.New("delivery task change stream stopped unexpectedly")
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-streamErrCh:
			return err
		default:
		}

		now = time.Now().UTC()
		var nextTask bson.M
		err := db.Collection("tasks").FindOne(
			ctx,
			bson.M{"status": "pending", "deadline": bson.M{"$exists": true}},
			options.FindOne().SetSort(bson.D{{Key: "deadline", Value: 1}}).SetProjection(bson.M{"deadline": 1}),
		).Decode(&nextTask)
		if err != nil && err != mongo.ErrNoDocuments {
			return err
		}

		deadline, hasDeadline := asTimeUTC(nextTask["deadline"])
		if !hasDeadline || deadline.After(now) {
			if !hasDeadline {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case err := <-streamErrCh:
					return err
				case <-wakeCh:
				}
			} else {
				wait := time.Until(deadline)
				if wait < 100*time.Millisecond {
					wait = 100 * time.Millisecond
				}
				timer := time.NewTimer(wait)
				select {
				case <-ctx.Done():
					timer.Stop()
					return ctx.Err()
				case err := <-streamErrCh:
					timer.Stop()
					return err
				case <-wakeCh:
					timer.Stop()
				case <-timer.C:
				}
			}
			continue
		}

		cur, err := db.Collection("tasks").Find(
			ctx,
			bson.M{"status": "pending", "deadline": bson.M{"$lte": now}},
			options.Find().SetSort(bson.D{{Key: "deadline", Value: 1}}).SetLimit(100),
		)
		if err != nil {
			return err
		}
		var dueTasks []bson.M
		if err := cur.All(ctx, &dueTasks); err != nil {
			cur.Close(ctx)
			return err
		}
		cur.Close(ctx)

		for _, task := range dueTasks {
			claimed, err := db.Collection("tasks").UpdateOne(
				ctx,
				bson.M{"_id": task["_id"], "status": "pending"},
				bson.M{"$set": bson.M{"status": "processing", "claimed_at": time.Now().UTC()}},
			)
			if err != nil {
				return err
			}
			if claimed.ModifiedCount == 0 {
				continue
			}

			execErr := func() error {
				userID, _ := database.ToInt64(task["user_id"])
				if userID == 0 {
					return errors.New("invalid expiry destination")
				}
				if deleted, _ := task["messages_deleted"].(bool); !deleted {
					msgIDs := StoredMessageIDs(task["message_ids"])
					if len(msgIDs) == 0 {
						return errors.New("missing delivered message IDs")
					}
					if err := DeleteScheduledMessages(DurableRetry(ctx), bot, userID, msgIDs); err != nil {
						slog.Warn("Could not bulk-delete messages; task will retry", "user_id", userID, "err", err)
						return err
					}
					if _, err := db.Collection("tasks").UpdateOne(ctx, bson.M{"_id": task["_id"]}, bson.M{"$set": bson.M{"messages_deleted": true}}); err != nil {
						return err
					}
				}

				var after bson.M
				if snapRaw, hasSnap := task["after_delete_snapshot"]; hasSnap {
					if snap, ok := database.AsMap(snapRaw); ok {
						if en, _ := snap["enabled"].(bool); en {
							after = snap
						}
					}
				} else {
					var doc bson.M
					if err := db.Collection("settings").FindOne(ctx, bson.M{"key": "after_delete", "enabled": true}).Decode(&doc); err == nil {
						after = doc
					} else if err != mongo.ErrNoDocuments {
						return err
					}
				}

				noticeID, hasNotice := database.ToInt64(task["notice_message_id"])
				attempted, _ := task["after_delete_attempted"].(bool)
				if after != nil && !attempted {
					text, _ := after["text"].(string)
					if text == "" {
						text = defaultAfterDeleteText
					}
					link, _ := task["deeplink"].(string)
					var afterBtns []gotgbot.InlineKeyboardButton
					if link != "" {
						btnText, _ := after["button_text"].(string)
						if btnText == "" {
							btnText = "↻ ʀᴇsᴛᴏʀᴇ ғɪʟᴇ ɴᴏᴡ!"
						}
						afterBtns = append(afterBtns, gotgbot.InlineKeyboardButton{Text: btnText, Url: link})
					}
					cbEn, _ := after["callback_button_enabled"].(bool)
					cbText, _ := after["callback_button_text"].(string)
					if cbEn && cbText != "" {
						afterBtns = append(afterBtns, gotgbot.InlineKeyboardButton{Text: cbText, CallbackData: "afterdelete:remove"})
					}
					var markup *gotgbot.InlineKeyboardMarkup
					if len(afterBtns) > 0 {
						markup = &gotgbot.InlineKeyboardMarkup{InlineKeyboard: [][]gotgbot.InlineKeyboardButton{afterBtns}}
					}
					if hasNotice && noticeID > 0 {
						opts := &gotgbot.EditMessageTextOpts{
							Text:               text,
							ChatId:             userID,
							MessageId:          noticeID,
							ParseMode:          "HTML",
							LinkPreviewOptions: &gotgbot.LinkPreviewOptions{IsDisabled: true},
						}
						if markup != nil {
							opts.ReplyMarkup = *markup
						}
						if _, _, err := bot.EditMessageTextWithContext(CustomContent(DurableRetry(ctx)), opts); err != nil && !(IsTelegramBadRequest(err) && strings.Contains(strings.ToLower(err.Error()), "message is not modified")) {
							slog.Error("After-delete replacement failed; expiry task will retry", "err", err)
							return err
						}
					} else {
						opts := &gotgbot.SendMessageOpts{
							ParseMode:          "HTML",
							LinkPreviewOptions: &gotgbot.LinkPreviewOptions{IsDisabled: true},
						}
						if markup != nil {
							opts.ReplyMarkup = markup
						}
						claimed, err := db.Collection("tasks").UpdateOne(ctx, bson.M{"_id": task["_id"], "status": "processing", "after_sending": bson.M{"$ne": true}}, bson.M{"$set": bson.M{"after_sending": true}})
						if err != nil {
							return err
						}
						if claimed.ModifiedCount != 1 {
							return errUnknownSend
						}
						if _, err := bot.SendMessageWithContext(CustomContent(DurableRetry(ctx)), userID, text, opts); err != nil {
							if !IsTelegramAPIError(err) {
								return errUnknownSend
							}
							if _, clearErr := db.Collection("tasks").UpdateOne(ctx, bson.M{"_id": task["_id"]}, bson.M{"$unset": bson.M{"after_sending": ""}}); clearErr != nil {
								return errUnknownSend
							}
							return err
						}
					}
				} else if after == nil && hasNotice && noticeID > 0 {
					if _, err := bot.DeleteMessageWithContext(DurableRetry(ctx), userID, noticeID, nil); err != nil && !(IsTelegramBadRequest(err) && strings.Contains(strings.ToLower(err.Error()), "message to delete not found")) {
						return err
					}
				}
				if _, err := db.Collection("tasks").UpdateOne(ctx, bson.M{"_id": task["_id"]}, bson.M{"$set": bson.M{"status": "done", "finished_at": time.Now().UTC(), "after_delete_attempted": after != nil}, "$unset": bson.M{"after_sending": ""}}); err != nil {
					return errUnknownSend
				}
				_, _ = db.Collection("tasks").DeleteOne(ctx, bson.M{"_id": task["_id"], "status": "done"})
				return nil
			}()

			if execErr != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				update := expiryFailure(task, execErr, time.Now().UTC())
				if _, err := db.Collection("tasks").UpdateOne(ctx, bson.M{"_id": task["_id"], "status": "processing"}, update); err != nil {
					return err
				}
			}
		}
	}
}
