//go:build integration

package handlers

import (
	"context"
	"errors"
	"fmt"
	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/ahirwarjay15/bot-go/internal/database"
	"github.com/ahirwarjay15/bot-go/internal/services"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Recover only under the exclusive polling lease. A persisted copy ID means
// only the pin is pending. Other interrupted sends cannot be safely replayed.
func recoverBroadcasts(ctx context.Context, db *mongo.Database) error {
	coll := db.Collection("broadcast_recipients")
	if _, err := coll.UpdateMany(ctx, bson.M{"status": "sending", "copied_id": bson.M{"$gt": 0}}, bson.M{"$set": bson.M{"status": "pending"}}); err != nil {
		return err
	}
	if _, err := coll.UpdateMany(ctx, bson.M{"status": "sending"}, bson.M{"$set": bson.M{"status": "unknown", "recovered_at": time.Now().UTC()}}); err != nil {
		return err
	}
	_, err := db.Collection("broadcast_jobs").UpdateMany(ctx, bson.M{"status": "reporting", "report_message_id": bson.M{"$gt": 0}}, bson.M{"$set": bson.M{"status": "processing"}})
	return err
}

// RunBroadcastWorker processes queued broadcasts using MongoDB Change Streams and 10-way concurrent delivery.
func RunBroadcastWorker(ctx context.Context, bot *gotgbot.Bot, db *mongo.Database) error {
	if err := recoverBroadcasts(ctx, db); err != nil {
		return err
	}
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{
			"$or": bson.A{
				bson.M{"ns.coll": bson.M{"$in": bson.A{"broadcast_jobs", "broadcast_drafts"}}, "operationType": "insert",
					"fullDocument.status": bson.M{"$in": bson.A{"queued", "preparing", "pending", "processing", "retry_requested"}}},
				bson.M{"ns.coll": bson.M{"$in": bson.A{"broadcast_jobs", "broadcast_drafts"}}, "operationType": "replace",
					"fullDocument.status": bson.M{"$in": bson.A{"queued", "preparing", "pending", "processing", "retry_requested"}}},
				bson.M{"ns.coll": bson.M{"$in": bson.A{"broadcast_jobs", "broadcast_drafts"}}, "operationType": "update",
					"updateDescription.updatedFields.status": bson.M{"$in": bson.A{"queued", "preparing", "pending", "processing", "retry_requested"}}},
			},
		}}},
	}
	// Only the wake-up matters. Keep the resume token and omit document bodies.
	pipeline = append(pipeline, bson.D{{Key: "$project", Value: bson.M{"_id": 1}}})
	streamOpts := options.ChangeStream().SetMaxAwaitTime(10 * time.Minute)
	stream, err := db.Watch(ctx, pipeline, streamOpts)
	if err != nil {
		return fmt.Errorf("broadcast change stream startup failed: %w", err)
	}
	defer stream.Close(services.RequestContext(bot))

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
			streamErrCh <- errors.New("broadcast change stream stopped unexpectedly")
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

		// Recover crash window between draft=queued and job insert
		if dCur, err := db.Collection("broadcast_drafts").Find(ctx, bson.M{"status": "queued"}, options.Find().SetLimit(20)); err == nil {
			for dCur.Next(ctx) {
				var draft bson.M
				if err := dCur.Decode(&draft); err != nil {
					dCur.Close(ctx)
					return err
				}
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
				_, err = db.Collection("broadcast_jobs").UpdateOne(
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
					options.UpdateOne().SetUpsert(true),
				)
				if err != nil {
					dCur.Close(ctx)
					return err
				}
			}
			dCur.Close(ctx)
			if err := dCur.Err(); err != nil {
				return err
			}
		} else {
			return err
		}

		var job bson.M
		err := db.Collection("broadcast_jobs").FindOneAndUpdate(
			ctx,
			bson.M{"status": bson.M{"$in": bson.A{"preparing", "pending", "processing", "retry_requested"}}},
			bson.M{"$set": bson.M{"worker_seen_at": time.Now().UTC()}},
			options.FindOneAndUpdate().SetSort(bson.D{{Key: "created_at", Value: 1}}),
		).Decode(&job)
		if err == mongo.ErrNoDocuments {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case err := <-streamErrCh:
				return err
			case <-wakeCh:
			}
			continue
		}
		if err != nil {
			return err
		}

		jobID := job["_id"]
		if job["status"] == "retry_requested" {
			_, err := db.Collection("broadcast_recipients").UpdateMany(ctx, bson.M{"job_id": jobID, "status": "failed"}, bson.M{"$set": bson.M{"status": "pending"}, "$inc": bson.M{"attempts": 1}, "$unset": bson.M{"error": "", "finished_at": "", "retry_at": ""}})
			if err != nil {
				return err
			}
		}
		if job["status"] != "processing" {
			if _, err := db.Collection("broadcast_jobs").UpdateOne(ctx, bson.M{"_id": jobID}, bson.M{"$set": bson.M{"status": "processing"}}); err != nil {
				return err
			}
		}
		if loaded, _ := job["recipients_loaded"].(bool); !loaded {
			if err := loadBroadcastRecipients(ctx, db, jobID); err != nil {
				return err
			}
		}
		for {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			// Claim up to 10 eligible recipients atomically
			var recipients []bson.M
			for i := 0; i < 10; i++ {
				claimTime := time.Now().UTC()
				var rec bson.M
				err := db.Collection("broadcast_recipients").FindOneAndUpdate(
					ctx,
					eligibleBroadcastRecipientFilter(jobID, claimTime),
					bson.M{
						"$set":   bson.M{"status": "sending", "attempted_at": claimTime},
						"$unset": bson.M{"retry_at": ""},
					},
					options.FindOneAndUpdate().SetSort(bson.D{{Key: "user_id", Value: 1}}),
				).Decode(&rec)
				if err == mongo.ErrNoDocuments {
					break
				}
				if err != nil {
					return err
				}
				recipients = append(recipients, rec)
			}

			if len(recipients) == 0 {
				retryNow := time.Now().UTC()
				var deferred bson.M
				if err := db.Collection("broadcast_recipients").FindOne(
					ctx,
					bson.M{"job_id": jobID, "status": "pending", "retry_at": bson.M{"$gt": retryNow}},
					options.FindOne().SetSort(bson.D{{Key: "retry_at", Value: 1}}).SetProjection(bson.M{"retry_at": 1}),
				).Decode(&deferred); err == nil {
					waitDur := broadcastRetryWaitDuration(deferred["retry_at"], retryNow)
					timer := time.NewTimer(waitDur)
					select {
					case <-ctx.Done():
						timer.Stop()
						return ctx.Err()
					case <-timer.C:
					}
					continue
				} else if err != mongo.ErrNoDocuments {
					return err
				}
				outstanding, err := db.Collection("broadcast_recipients").CountDocuments(ctx, bson.M{"job_id": jobID, "status": bson.M{"$in": bson.A{"pending", "sending"}}})
				if err != nil {
					return err
				}
				if outstanding > 0 {
					continue
				}

				finalized, err := db.Collection("broadcast_jobs").UpdateOne(
					ctx,
					bson.M{"_id": jobID, "status": bson.M{"$in": bson.A{"preparing", "pending", "processing"}}},
					bson.M{"$set": bson.M{"status": "reporting", "reporting_at": time.Now().UTC()}},
				)
				if err != nil {
					return err
				}
				if finalized.ModifiedCount != 1 {
					break
				}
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
				if _, err := db.Collection("broadcast_jobs").UpdateOne(ctx, bson.M{"_id": jobID}, bson.M{"$set": bson.M{"status": status, "counts": combined, "failed_count": counts["failed"], "last_reported_at": time.Now().UTC()}}); err != nil {
					return err
				}
				if status == "completed" {
					if _, err := db.Collection("broadcast_recipients").DeleteMany(ctx, bson.M{"job_id": jobID}); err != nil {
						return err
					}
					if _, err := db.Collection("broadcast_jobs").DeleteOne(ctx, bson.M{"_id": jobID}); err != nil {
						return err
					}
				}
				break
			}

			var wg sync.WaitGroup
			failures := make(chan error, len(recipients))
			for _, rec := range recipients {
				wg.Add(1)
				go func() {
					defer wg.Done()
					defer func() {
						if recover() != nil {
							failures <- errors.New("broadcast recipient worker panic")
						}
					}()
					if err := deliverBroadcastRecipient(ctx, bot, db, job, rec); err != nil {
						failures <- err
					}
				}()
			}
			wg.Wait()
			close(failures)
			if err := <-failures; err != nil {
				return err
			}
		}
	}
}
func loadBroadcastRecipients(ctx context.Context, db *mongo.Database, jobID any) error {
	cur, err := db.Collection("users").Find(ctx, bson.M{}, options.Find().SetProjection(bson.M{"id": 1, "_id": 0}))
	if err != nil {
		return err
	}
	defer cur.Close(ctx)
	var batch []mongo.WriteModel
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		_, err := db.Collection("broadcast_recipients").BulkWrite(ctx, batch, options.BulkWrite().SetOrdered(false))
		batch = batch[:0]
		return err
	}
	count := 0
	for cur.Next(ctx) {
		var row struct {
			IDs string `bson:"id"`
		}
		if err := cur.Decode(&row); err != nil {
			return err
		}
		for part := range strings.SplitSeq(row.IDs, ",") {
			if part == "" {
				continue
			}
			uid, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
			if err != nil || uid <= 0 {
				return errors.New("invalid broadcast recipient record")
			}
			model := mongo.NewUpdateOneModel().SetFilter(bson.M{"job_id": jobID, "user_id": uid}).SetUpdate(bson.M{"$setOnInsert": bson.M{"status": "pending"}}).SetUpsert(true)
			batch = append(batch, model)
			count++
			if len(batch) == 1000 {
				if err := flush(); err != nil {
					return err
				}
			}
		}
	}
	if err := cur.Err(); err != nil {
		return err
	}
	if err := flush(); err != nil {
		return err
	}
	_, err = db.Collection("broadcast_jobs").UpdateOne(ctx, bson.M{"_id": jobID}, bson.M{"$set": bson.M{"recipients_loaded": true, "recipient_count": count}})
	return err
}
