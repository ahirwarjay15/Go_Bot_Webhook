package webhook

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/ahirwarjay15/bot-go/internal/handlers"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func rows(ctx context.Context, c *mongo.Collection, filter bson.M, limit int, projection bson.M) ([]bson.M, error) {
	cur, err := c.Find(ctx, filter, options.Find().SetLimit(int64(limit)).SetProjection(projection))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var docs []bson.M
	err = cur.All(ctx, &docs)
	return docs, err
}

// A pending expiry or queued draft is itself an outbox record. Link it to
// its event in one Mongo transaction. Never publish from a transaction.
func (a *App) link(ctx context.Context, c *mongo.Collection, filter bson.M, fields bson.M, e Event) error {
	session, err := a.DB.Client().StartSession()
	if err != nil {
		return err
	}
	defer session.EndSession(ctx)
	var next Event
	_, err = session.WithTransaction(ctx, func(tx context.Context) (any, error) {
		next = Event{}
		fields["linked"] = e.ID
		r, err := c.UpdateOne(tx, filter, bson.M{"$set": fields})
		if err != nil || r.MatchedCount == 0 {
			return nil, err
		}
		if e.Kind == "broadcast" && filter["status"] == "retry_requested" {
			// Only the winner can reset failed recipients, before any delivery.
			if _, err = a.DB.Collection("broadcast_recipients").UpdateMany(tx, bson.M{"job_id": e.Record, "status": "failed"}, bson.M{"$set": bson.M{"status": "pending"}, "$unset": bson.M{"retry_at": "", "error": "", "finished_at": ""}}); err != nil {
				return nil, err
			}
		}
		next, err = a.insert(tx, e)
		return nil, err
	})
	if err != nil || next.ID == "" {
		return err
	}
	return a.publish(ctx, next)
}
func (a *App) bridge(ctx context.Context, n int) error {
	tasks := a.DB.Collection("tasks")
	items, err := rows(ctx, tasks, bson.M{"status": "pending", "linked": nil, "deadline": bson.M{"$type": "date"}, "_id": bson.M{"$type": "objectId"}, "after_sending": bson.M{"$ne": true}}, n, bson.M{"deadline": 1, "final_retry_at": 1, "after_sending": 1})
	if err != nil {
		return err
	}
	var failures error
	for _, item := range items {
		id, ok := item["_id"].(bson.ObjectID)
		if !ok || item["after_sending"] == true {
			failures = errors.New("review legacy task")
			continue
		}
		due := item["deadline"].(bson.DateTime).Time().UTC()
		key := fmt.Sprintf("%d:d:%s:%t", a.ID, id.Hex(), item["final_retry_at"] != nil)
		err = a.link(ctx, tasks, bson.M{"_id": id, "status": "pending", "linked": nil, "deadline": due}, bson.M{}, Event{ID: key, Kind: "expiry", Record: id, Due: due})
		failures = errors.Join(failures, err)
	}
	drafts := a.DB.Collection("broadcast_drafts")
	items, err = rows(ctx, drafts, bson.M{"status": "queued"}, n, nil)
	if err != nil {
		return err
	}
	for _, draft := range items {
		session, e := a.DB.Client().StartSession()
		if e != nil {
			return e
		}
		_, err = session.WithTransaction(ctx, func(tx context.Context) (any, error) {
			r, e := drafts.UpdateOne(tx, bson.M{"_id": draft["_id"], "status": "queued"}, bson.M{"$set": bson.M{"status": "running"}})
			if e != nil || r.MatchedCount == 0 {
				return nil, e
			}
			return handlers.MaterializeBroadcast(tx, a.DB, draft)
		})
		session.EndSession(ctx)
		if err != nil {
			return err
		}
	}
	jobs := a.DB.Collection("broadcast_jobs")
	items, err = rows(ctx, jobs, bson.M{"status": bson.M{"$in": bson.A{"preparing", "retry_requested"}}}, n, bson.M{"status": 1, "retry_key": 1})
	if err != nil {
		return err
	}
	for _, job := range items {
		id := job["_id"].(bson.ObjectID)
		key := fmt.Sprintf("%d:b:%s:%v", a.ID, id.Hex(), job["retry_key"])
		err = a.link(ctx, jobs, bson.M{"_id": id, "status": job["status"], "retry_key": job["retry_key"]}, bson.M{"status": "processing"}, Event{ID: key, Kind: "broadcast", Record: id, Due: a.Now().UTC()})
		failures = errors.Join(failures, err)
	}
	return failures
}
func (a *App) recoverWork(ctx context.Context, limit int) error {
	err := a.bridge(ctx, limit)
	return errors.Join(err, a.republish(ctx, limit))
}
func (a *App) republish(ctx context.Context, limit int) error {
	now := a.Now().UTC()
	filter := bson.M{"next": bson.M{"$lte": now}, "active": true}
	cur, err := a.events().Find(ctx, filter, options.Find().SetLimit(int64(limit)).SetSort(bson.D{{Key: "next", Value: 1}}).SetProjection(bson.M{"raw": 0}))
	if err != nil {
		return err
	}
	defer cur.Close(ctx)
	var list []Event
	if err = cur.All(ctx, &list); err != nil {
		return err
	}
	if len(list) > 0 {
		slog.Warn("Reclaiming expired leases or queue intents", "count", len(list))
	}
	var failures error
	for _, e := range list {
		key := bson.M{"_id": e.ID, "generation": e.Generation, "next": e.Next, "active": true}
		fields := bson.M{"status": "retryable", "publication": "new", "next": now.Add(30 * time.Second)}
		update := bson.M{"$set": fields}
		// A lost publication response can reuse its provider deduplication key.
		// A missing or consumed callback must receive a new generation.
		if e.Publication == "sent" || e.Status == "processing" {
			update["$inc"] = bson.M{"generation": 1}
		}
		var next Event
		err = a.events().FindOneAndUpdate(ctx, key, update, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&next)
		if err == mongo.ErrNoDocuments {
			continue
		}
		if err != nil {
			return err
		}
		failures = errors.Join(failures, a.publish(ctx, next))
	}
	return failures
}

func prune(ctx context.Context, c *mongo.Collection, filter bson.M, n int) error {
	docs, err := rows(ctx, c, filter, n, bson.M{"_id": 1})
	if err != nil || len(docs) == 0 {
		return err
	}
	var ids bson.A
	for _, d := range docs {
		ids = append(ids, d["_id"])
	}
	filter["_id"] = bson.M{"$in": ids}
	_, err = c.DeleteMany(ctx, filter)
	return err
}
func (a *App) daily(ctx context.Context) error {
	now := a.Now().UTC()
	ist := time.FixedZone("IST", 19800)
	local := now.In(ist)
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, ist)
	if local.Hour() < 4 {
		day = day.AddDate(0, 0, -1)
	}
	meta := a.DB.Collection("wh_meta")
	if err := meta.FindOne(ctx, bson.M{"_id": "cleanup", "day": bson.M{"$gte": day}}).Err(); err == nil {
		return nil
	} else if err != mongo.ErrNoDocuments {
		return err
	}
	tasks := a.DB.Collection("tasks")
	failed, err := rows(ctx, tasks, bson.M{"status": "failed", "exhausted_at": bson.M{"$lt": day}, "retry_count": bson.M{"$gte": 3}, "final_retry_at": nil}, 50, bson.M{"_id": 1})
	if err != nil {
		return err
	}
	for _, r := range failed {
		if _, err = tasks.UpdateOne(ctx, bson.M{"_id": r["_id"], "status": "failed", "final_retry_at": nil}, bson.M{"$set": bson.M{"status": "pending", "final_retry_at": now, "deadline": now}, "$unset": bson.M{"linked": ""}}); err != nil {
			return err
		}
	}
	cutoff := now.Add(-retention)
	for name, f := range map[string]bson.M{
		"tasks":             {"status": "done", "finished_at": bson.M{"$lt": cutoff}},
		"delivery_requests": {"status": bson.M{"$in": bson.A{"done", "failed"}}, "updated_at": bson.M{"$lt": cutoff}},
		"broadcast_drafts":  {"status": "draft", "$or": bson.A{bson.M{"event": nil, "created_at": bson.M{"$lt": now.Add(-24 * time.Hour)}}, bson.M{"presented_at": bson.M{"$lt": now.Add(-24 * time.Hour)}}}},
	} {
		if err = prune(ctx, a.DB.Collection(name), f, 1000); err != nil {
			return err
		}
	}
	jobs := a.DB.Collection("broadcast_jobs")
	docs, err := rows(ctx, jobs, bson.M{"status": "completed", "last_reported_at": bson.M{"$lt": cutoff}}, 8, bson.M{"_id": 1})
	if err != nil {
		return err
	}
	for _, d := range docs {
		rec := a.DB.Collection("broadcast_recipients")
		if err = prune(ctx, rec, bson.M{"job_id": d["_id"], "status": bson.M{"$in": bson.A{"sent", "blocked", "skipped_banned"}}}, 500); err != nil {
			return err
		}
		if rec.FindOne(ctx, bson.M{"job_id": d["_id"]}).Err() == mongo.ErrNoDocuments {
			if _, err = jobs.DeleteOne(ctx, bson.M{"_id": d["_id"], "status": "completed"}); err != nil {
				return err
			}
		}
	}
	joins := a.DB.Collection("pending_join_requests")
	before := now.Add(-15 * 24 * time.Hour)
	docs, err = rows(ctx, joins, bson.M{"users.t": bson.M{"$lte": before}}, 32, bson.M{"_id": 1})
	if err != nil {
		return err
	}
	for _, d := range docs {
		if _, err = joins.UpdateOne(ctx, d, bson.M{"$pull": bson.M{"users": bson.M{"t": bson.M{"$lte": before}}}}); err != nil {
			return err
		}
		if _, err = joins.DeleteOne(ctx, bson.M{"_id": d["_id"], "users": bson.M{"$size": 0}}); err != nil {
			return err
		}
	}
	if err = a.recoverWork(ctx, 20); err != nil {
		return err
	}
	_, err = meta.UpdateOne(ctx, bson.M{"_id": "cleanup"}, bson.M{"$max": bson.M{"day": day}}, options.UpdateOne().SetUpsert(true))
	return err
}
