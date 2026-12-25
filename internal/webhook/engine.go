package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/ahirwarjay15/bot-go/internal/database"
	"github.com/ahirwarjay15/bot-go/internal/fsm"
	"github.com/ahirwarjay15/bot-go/internal/handlers"
	"github.com/ahirwarjay15/bot-go/internal/services"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const lease = 90 * time.Second
const retention = 7 * 24 * time.Hour
const horizon = 6 * 24 * time.Hour

var lost = errors.New("claim lost")
var ambiguous = errors.New("unresolved Telegram mutation")
var stop = errors.New("checkpoint and suspend")

type Event struct {
	ID                                          string `bson:"_id"`
	Kind, Status, Actor, Owner, Publication     string
	User, Order, Generation, Attempts, Failures int64
	Record                                      bson.ObjectID
	Raw                                         []byte `bson:"raw,omitempty"`
	Due, Next                                   time.Time
	Active                                      bool
	Panel                                       int64
}
type session struct {
	Version int64
	Data    []byte
	Expires time.Time
}
type attempt struct {
	*App
	ev     Event
	ctx    context.Context
	sess   session
	store  *fsm.MemoryStorage
	until  time.Time
	fault  error
	seen   map[string]int
	calls  int
	budget time.Time
}

func (a *App) events() *mongo.Collection { return a.DB.Collection("wh_events") }
func (a *App) insert(ctx context.Context, e Event) (Event, error) {
	e.Status = "pending"
	e.Publication = "new"
	e.Generation = 1
	e.Next = a.Now().UTC().Add(10 * time.Second)
	e.Active = true
	var current Event
	err := a.events().FindOneAndUpdate(ctx, bson.M{"_id": e.ID}, bson.M{"$setOnInsert": e}, options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)).Decode(&current)
	if mongo.IsDuplicateKeyError(err) {
		err = a.events().FindOne(ctx, bson.M{"_id": e.ID}).Decode(&current)
	}
	return current, err
}
func (a *App) publish(ctx context.Context, e Event) error {
	if !e.Active || e.Status == "processing" || e.Publication == "sent" {
		return nil
	}
	now := a.Now().UTC()
	at := e.Due
	if at.After(now.Add(horizon)) {
		at = now.Add(horizon)
	}
	if at.Before(now) {
		at = now
	}
	filter := bson.M{"_id": e.ID, "active": true, "generation": e.Generation, "status": e.Status, "publication": bson.M{"$in": bson.A{"new", "failed"}}}
	res, err := a.events().UpdateOne(ctx, filter, bson.M{"$set": bson.M{"publication": "publishing", "next": now.Add(30 * time.Second), "wake": at}})
	if err != nil || res.ModifiedCount == 0 {
		return err
	}
	filter["publication"] = "publishing"
	err = a.Queue.Publish(ctx, Ticket{e.ID, e.Generation, a.ID, a.Epoch}, at)
	fields := bson.M{"publication": "sent", "next": at.Add(10 * time.Minute)}
	if err != nil {
		fields = bson.M{"publication": "failed", "next": now.Add(time.Minute)}
		slog.Warn("Durable publication needs recovery")
	}
	_, saveErr := a.events().UpdateOne(ctx, filter, bson.M{"$set": fields, "$inc": bson.M{"publications": 1}})
	return errors.Join(err, saveErr)
}
func (a *App) run(ctx context.Context, id string, gen int64, inline bool) (err error) {
	now := a.Now().UTC()
	key := bson.M{"_id": id, "generation": gen, "active": true}
	var event Event
	err = a.events().FindOne(ctx, key).Decode(&event)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil
	}
	if err != nil {
		return err
	}
	if event.Status == "processing" && event.Next.After(now) {
		return nil
	}
	if event.Due.After(now) && inline {
		return a.publish(ctx, event)
	}
	key["$or"] = bson.A{bson.M{"status": bson.M{"$in": bson.A{"pending", "retryable"}}}, bson.M{"status": "processing", "next": bson.M{"$lte": now}}}
	owner := bson.NewObjectID().Hex()
	err = a.events().FindOneAndUpdate(ctx, key, bson.M{"$set": bson.M{"owner": owner, "status": "processing", "next": now.Add(lease)}, "$inc": bson.M{"attempts": 1}}, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&event)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil
	}
	if err != nil {
		return err
	}
	// A failed invocation must not make its next delivery acknowledge an
	// abandoned live lease. Only release our own claim, after all synchronous
	// operations and session-release defers have returned.
	defer func() {
		if err != nil {
			a.releaseFailedClaim(ctx, event)
		}
	}()
	t := &attempt{App: a, ev: event, ctx: services.WithScope(database.WithOrigin(ctx, id), id), seen: map[string]int{}, budget: time.Now().Add(32 * time.Second)}
	if event.Due.After(now) {
		return t.retry(event.Due, "early")
	}
	if !inline {
		slog.Info("Scheduler callback claimed", "late_ms", now.Sub(event.Due).Milliseconds())
	}
	if inline {
		t.budget = time.Now().Add(5 * time.Second)
	}
	if event.Actor != "" {
		// Serialize only this actor. The transaction below fences the writer by
		// the session version, event generation and claim nonce.
		sessions := a.DB.Collection("wh_sessions")
		err = sessions.FindOneAndUpdate(ctx, bson.M{"_id": event.Actor, "$or": bson.A{bson.M{"until": bson.M{"$lte": now}}, bson.M{"until": bson.M{"$exists": false}}}}, bson.M{"$set": bson.M{"owner": owner, "until": now.Add(lease)}, "$unset": bson.M{"purge": ""}, "$inc": bson.M{"version": 1}}, options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)).Decode(&t.sess)
		if mongo.IsDuplicateKeyError(err) {
			return t.retry(now.Add(2*time.Second), "busy")
		}
		if err != nil {
			return err
		}
		defer func() {
			_, _ = sessions.UpdateOne(ctx, t.sessionKey(), bson.M{"$unset": bson.M{"until": "", "owner": ""}})
		}()
		if !t.sess.Expires.IsZero() && !t.sess.Expires.After(now) {
			// Never extend an expired snapshot if the next update is suspended.
			result, err := sessions.UpdateOne(ctx, t.sessionKey(), bson.M{"$unset": bson.M{"data": "", "expires": ""}})
			if err != nil {
				return err
			}
			if result.MatchedCount != 1 {
				return lost
			}
			t.sess = session{Version: t.sess.Version}
		}
		if event.Kind == "update" {
			var prior Event
			err = a.events().FindOne(ctx, bson.M{"active": true, "actor": event.Actor, "order": bson.M{"$gt": 0, "$lt": event.Order}}, options.FindOne().SetSort(bson.D{{Key: "order", Value: 1}})).Decode(&prior)
			if err == nil {
				due := now.Add(2 * time.Second)
				if prior.Due.After(due) {
					due = prior.Due.Add(time.Second)
				}
				return t.retry(due, "ordered")
			}
			if !errors.Is(err, mongo.ErrNoDocuments) {
				return err
			}
		}
		t.store, err = fsm.Restore(t.sess.Data)
		if err != nil {
			return t.finish("ambiguous")
		}
	}
	err = t.execute()
	if errors.Is(t.fault, lost) {
		// Leave the claim to its actual owner or bounded lease recovery.
		return lost
	}
	if errors.Is(t.fault, ambiguous) || errors.Is(err, ambiguous) {
		return t.finish("ambiguous")
	}
	if !t.until.IsZero() {
		return t.retry(t.until, "suspended")
	}
	if t.fault != nil {
		err = t.fault
	}
	if err != nil {
		if services.IsTelegramAPIError(err) || event.Failures >= 9 {
			return t.finish("dead")
		}
		return t.retry(now.Add(time.Minute), "error")
	}
	return t.finish("completed")
}
func (a *App) releaseFailedClaim(ctx context.Context, ev Event) {
	receipt, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	filter := bson.M{"_id": ev.ID, "generation": ev.Generation, "owner": ev.Owner, "status": "processing", "active": true}
	_, err := a.events().UpdateOne(receipt, filter, bson.M{"$min": bson.M{"next": a.Now().UTC()}})
	if err != nil {
		slog.Warn("Failed claim release needs lease recovery")
	}
}
func (t *attempt) sessionKey() bson.M {
	return bson.M{"_id": t.ev.Actor, "version": t.sess.Version, "owner": t.ev.Owner}
}
func (t *attempt) key() bson.M {
	return bson.M{"_id": t.ev.ID, "owner": t.ev.Owner, "status": "processing", "generation": t.ev.Generation, "active": true, "next": bson.M{"$gt": t.Now()}}
}
func (t *attempt) retry(at time.Time, reason string) error {
	// The prior FSM belongs to the suspended update until it can run again.
	if t.ev.Actor != "" && t.sess.Version > 0 && !t.sess.Expires.IsZero() && at.After(t.sess.Expires.Add(-time.Hour)) {
		if _, err := t.DB.Collection("wh_sessions").UpdateOne(t.ctx, t.sessionKey(), bson.M{"$max": bson.M{"expires": at.Add(24 * time.Hour)}}); err != nil {
			return err
		}
	}
	var next Event
	inc := bson.M{"generation": 1}
	if reason == "error" {
		inc["failures"] = 1
	}
	err := t.events().FindOneAndUpdate(t.ctx, t.key(), bson.M{"$set": bson.M{"status": "retryable", "publication": "new", "reason": reason, "due": ceil(at), "next": t.Now().UTC().Add(10 * time.Second)}, "$inc": inc}, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&next)
	if err != nil {
		return err
	}
	return t.publish(t.ctx, next)
}
func ceil(at time.Time) time.Time {
	return at.UTC().Add(time.Millisecond - 1).Truncate(time.Millisecond)
}
func (t *attempt) finish(status string) error {
	ctx := t.ctx
	now := t.Now().UTC()
	fields := bson.M{"active": false, "status": status, "finished": now}
	unset := bson.M{"next": "", "owner": ""}
	if status == "completed" {
		fields["purge"] = now.Add(retention)
		unset["raw"] = ""
	} else {
		slog.Warn("Event needs operator review")
	}
	var child Event
	commit := func(ctx context.Context) (any, error) {
		if status != "completed" && t.ev.Kind == "broadcast" {
			if _, err := t.DB.Collection("broadcast_jobs").UpdateOne(ctx, bson.M{"_id": t.ev.Record, "linked": t.ev.ID, "status": "processing"}, bson.M{"$set": bson.M{"status": "review", "failure": status, "failed_at": now}}); err != nil {
				return nil, err
			}
		}
		if status != "completed" && t.ev.Kind == "expiry" {
			state := "permanent_failure"
			if status == "ambiguous" {
				state = "unknown"
			}
			if _, err := t.DB.Collection("tasks").UpdateOne(ctx, bson.M{"_id": t.ev.Record, "status": "pending", "linked": t.ev.ID}, bson.M{"$set": bson.M{"status": state, "failed_at": now}}); err != nil {
				return nil, err
			}
		}
		if status != "completed" && t.ev.Kind == "update" {
			// Even when one copy or a notice is unresolved, expire every known ID.
			_, err := t.DB.Collection("tasks").UpdateOne(ctx, bson.M{"event": t.ev.ID, "status": "delivering", "message_ids.0": bson.M{"$exists": true}}, mongo.Pipeline{{{Key: "$set", Value: bson.M{"status": "pending", "partial": true, "deadline": bson.M{"$ifNull": bson.A{"$deadline", bson.M{"$add": bson.A{now, bson.M{"$multiply": bson.A{60000, "$interval_minutes"}}}}}}}}}})
			if err != nil {
				return nil, err
			}
		}

		if t.store != nil && status == "completed" {
			data, err := t.store.Snapshot()
			if err != nil {
				return nil, err
			}
			uid := t.ev.User
			d := t.store.GetData(uid, uid)
			panel, _ := database.ToInt64(d["panel_message_id"])
			state := bson.M{"data": data, "expires": now.Add(24 * time.Hour), "purge": now.Add(48 * time.Hour)}
			if d["generation_running"] == true && t.store.GetState(uid, uid) == handlers.StateAnimeGenerating {
				state["expires"] = time.Time{}
				state["purge"] = nil
				if (t.ev.Kind == "update" && d["generation_event"] == t.ev.ID) || (t.ev.Kind == "anime" && panel == t.ev.Panel) {
					delay := time.Second
					if t.ev.Kind == "anime" {
						delay = 4 * time.Second
					}
					idx, _ := database.ToInt64(d["generation_index"])
					child, err = t.insert(ctx, Event{ID: fmt.Sprintf("%d:a:%d:%d:%d:%d", t.ID, uid, panel, idx, t.sess.Version), Kind: "anime", Actor: t.ev.Actor, User: uid, Panel: panel, Due: now.Add(delay)})
					if err != nil {
						return nil, err
					}
				}
			}
			r, err := t.DB.Collection("wh_sessions").UpdateOne(ctx, t.sessionKey(), bson.M{"$set": state, "$unset": bson.M{"until": "", "owner": ""}})
			if err != nil {
				return nil, err
			}
			if r.MatchedCount != 1 {
				return nil, lost
			}
		}
		r, err := t.events().UpdateOne(ctx, t.key(), bson.M{"$set": fields, "$unset": unset})
		if err == nil && r.MatchedCount != 1 {
			err = lost
		}
		return nil, err
	}
	if t.store != nil || status != "completed" {
		session, err := t.DB.Client().StartSession()
		if err != nil {
			return err
		}
		defer session.EndSession(ctx)
		if _, err = session.WithTransaction(ctx, commit); err != nil {
			return err
		}
	} else if _, err := commit(ctx); err != nil {
		return err
	}
	if status == "completed" {
		_, err := t.DB.Collection("wh_effects").UpdateMany(ctx, bson.M{"event": t.ev.ID, "state": bson.M{"$in": bson.A{"confirmed", "rejected"}}}, bson.M{"$set": bson.M{"purge": now.Add(retention)}, "$unset": bson.M{"response": ""}})
		if err != nil {
			return err
		}
	}
	if child.ID != "" {
		if err := t.publish(ctx, child); err != nil {
			return err
		}
	}
	if t.ev.Kind == "update" {
		return errors.Join(t.bridge(ctx, 4), t.republish(ctx, 2))
	}
	return nil
}
func (t *attempt) execute() (err error) {
	if t.ev.Generation < 1 || t.ev.Owner == "" {
		return lost
	}
	defer func() {
		if recover() != nil {
			err = stop
		}
	}()
	c := &services.NoPreviewBotClient{BaseBotClient: t.Client, Intercept: t.call}
	c.Bind(t.ctx)
	b, err := gotgbot.NewBot(t.Config.BotToken, &gotgbot.BotOpts{BotClient: c, DisableTokenCheck: true})
	if err != nil || b.Id != t.ID {
		return errors.New("bot identity")
	}
	d := &database.Database{Settings: t.Config, DB: t.DB, Client: t.DB.Client()}
	switch t.ev.Kind {
	case "menus":
		services.ConfigureBotCommands(t.ctx, b, t.Config, t.DB)
		return nil
	case "update":
		var u gotgbot.Update
		if err = json.Unmarshal(t.ev.Raw, &u); err != nil {
			return err
		}
		var dest int64
		if (u.Message != nil && u.Message.Chat.Id < 0) || u.CallbackQuery != nil {
			dest, err = handlers.LoadAnimeLinksChannel(t.ctx, t.DB, t.ID)
			if err != nil {
				return err
			}
		}
		dispatcher := buildDispatcher(dest, func(e error) { err = e }, t.Config, d, t.store)
		if e := dispatcher.ProcessUpdate(b, &u, nil); e != nil {
			return e
		}
		return err
	case "anime":
		t.gate()
		data := t.store.GetData(t.ev.User, t.ev.User)
		panel, _ := database.ToInt64(data["panel_message_id"])
		if !services.IsOwner(t.ev.User, t.Config) || data["generation_running"] != true || panel != t.ev.Panel {
			return nil
		}
		handlers.RunAnimeGeneration(b, t.ev.User, t.Config, d, t.store)
		return nil
	case "expiry":
		err := services.Expire(t.ctx, b, t.DB, t.ev.Record, t.Now(), t.ev.ID)
		var later *services.ExpiryDeferred
		if errors.As(err, &later) {
			t.pause(later.Due)
		}
		return err
	case "broadcast":
		due, e := handlers.BroadcastChunk(t.ctx, b, t.DB, t.ev.Record, t.Now(), t.Config)
		if e == nil && !due.IsZero() {
			t.until = due
		}
		return e
	}
	return errors.New("unknown work")
}

func (a *App) Active(ctx context.Context) bool { return a.enabled(ctx) == nil }
func (a *App) Operate(ctx context.Context, action string) error {
	if err := a.enabled(ctx); err != nil {
		return err
	}
	if action == "recover" {
		return a.recoverWork(ctx, 20)
	}
	if action != "menus" {
		return errors.New("unsupported operation")
	}
	ev, err := a.insert(ctx, Event{ID: fmt.Sprintf("%d:menus:%s", a.ID, bson.NewObjectID().Hex()), Kind: "menus", Due: a.Now().UTC()})
	if err != nil {
		return err
	}
	return a.run(ctx, ev.ID, ev.Generation, false)
}
