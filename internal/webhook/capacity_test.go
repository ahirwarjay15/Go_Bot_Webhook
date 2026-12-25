//go:build integration && linux

package webhook

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/event"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readconcern"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

type traffic struct{ tx, rx, opens atomic.Int64 }
type meteredConn struct {
	net.Conn
	meter *traffic
}

func (c meteredConn) Write(p []byte) (int, error) {
	n, e := c.Conn.Write(p)
	c.meter.tx.Add(int64(n))
	return n, e
}
func (c meteredConn) Read(p []byte) (int, error) {
	n, e := c.Conn.Read(p)
	c.meter.rx.Add(int64(n))
	return n, e
}
func (m *traffic) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	var d net.Dialer
	c, e := d.DialContext(ctx, network, address)
	if e != nil {
		return nil, e
	}
	m.opens.Add(1)
	return meteredConn{c, m}, nil
}
func (m *traffic) sample() string {
	return fmt.Sprintf("%d/%d/%d", m.tx.Swap(0), m.rx.Swap(0), m.opens.Swap(0))
}
func usage() (time.Duration, int64) {
	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
		panic(err)
	}
	return time.Duration(u.Utime.Nano() + u.Stime.Nano()), u.Maxrss
}

func TestReleaseCapacity(t *testing.T) {
	a, f := setup(t)
	var peak, busy, commands atomic.Int64
	var db, tg traffic
	pool := &event.PoolMonitor{Event: func(e *event.PoolEvent) {
		switch e.Type {
		case event.ConnectionCheckedOut:
			n := busy.Add(1)
			for prior := peak.Load(); prior < n; prior = peak.Load() {
				if peak.CompareAndSwap(prior, n) {
					break
				}
			}
		case event.ConnectionCheckedIn:
			busy.Add(-1)
		}
	}}
	monitor := &event.CommandMonitor{Started: func(context.Context, *event.CommandStartedEvent) { commands.Add(1) }}
	cl, err := mongo.Connect(options.Client().ApplyURI(a.Config.MongoDBURI).SetWriteConcern(writeconcern.Majority()).SetReadConcern(readconcern.Majority()).SetMaxPoolSize(6).SetMaxConnecting(2).SetTimeout(5 * time.Second).SetBSONOptions(&options.BSONOptions{DefaultDocumentM: true}).SetPoolMonitor(pool).SetMonitor(monitor).SetDialer(&db))
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Disconnect(context.Background())
	a = cold(a)
	a.DB = cl.Database(a.Config.MongoDBDBName)
	a.Client.Client.Transport.(*http.Transport).DialContext = tg.DialContext
	put(t, a, "files", bson.M{"key": "Abc1234", "id": "5"})
	put(t, a, "settings", bson.M{"key": "animation", "file_animation_text": "Blink"})
	update(t, a, 1, start)
	id := 1
	measure := func(label string, n int, concurrent bool, work func(int) int) {
		t.Helper()
		lat := make([]time.Duration, n)
		db.sample()
		tg.sample()
		commands.Store(0)
		peak.Store(0)
		before := len(f.trace)
		q := len(f.queue)
		call := func(i int) int {
			begin := time.Now()
			code := work(i)
			lat[i] = time.Since(begin)
			return code
		}
		cpu, _ := usage()
		begin := time.Now()
		if concurrent {
			parallelRequests(t, n, call)
		} else {
			for i := range n {
				if code := call(i); code != 204 {
					t.Fatal(label, i, code)
				}
			}
		}
		wall := time.Since(begin)
		after, rss := usage()
		slices.Sort(lat)
		t.Logf("%s n=%d wall=%v p50=%v p95=%v p99=%v cpu=%v RSS_KiB=%d Mongo=%d peak=%d db_tx/rx/open=%s tg=%d tg_tx/rx/open=%s publishes=%d", label, n, wall, lat[(n-1)/2], lat[(95*n-1)/100], lat[(99*n-1)/100], after-cpu, rss, commands.Load(), peak.Load(), db.sample(), len(f.trace)-before, tg.sample(), len(f.queue)-q)
		if peak.Load() > 6 {
			t.Fatal("pool bound")
		}
	}
	for _, n := range []int{1, 10, 50, 100} {
		startTicket := len(f.queue)
		before := f.calls["copyMessage"]
		measure("users", n, true, func(i int) int {
			return request(cold(a), "telegram", "POST", memberMessage(id+i+1, 1000+id+i, start), a.Secret)
		})
		id += n
		// Recover legitimately deferred work on a slow, race-instrumented runner.
		for k := startTicket; k < len(f.queue) && k < startTicket+3*n; k++ {
			tick(t, a, f, k)
		}
		if f.calls["copyMessage"]-before != n {
			t.Fatal(n, f.calls, len(f.queue))
		}
		assertCount(t, a, "delivery_requests", bson.M{"status": "done"}, int64(id))
	}
	if os.Getenv("RUN_LOCAL_TIMINGS") != "1" {
		return
	}
	one := func(i int) int { id++; return request(a, "telegram", "POST", fixtureMessage(id, start), a.Secret) }
	trace := len(f.trace)
	measure("single", 100, false, one)
	var hold, gap []time.Duration
	for i := trace + 2; i < len(f.trace); i++ {
		if f.trace[i].Method == "copyMessage" && f.trace[i-1].Method == "deleteMessage" && f.trace[i-2].Text == "<i>Blink</i>" {
			hold = append(hold, f.trace[i-1].At.Sub(f.trace[i-2].At))
			gap = append(gap, f.trace[i].At.Sub(f.trace[i-1].At))
		}
	}
	if len(hold) != 100 {
		t.Fatal(len(hold))
	}
	slices.Sort(hold)
	slices.Sort(gap)
	t.Log("blink p50/p95/p99 send-delete", hold[49], hold[94], hold[98], "delete-copy", gap[49], gap[94], gap[98])
	if _, err := a.DB.Collection("files").UpdateOne(t.Context(), bson.M{"key": "Abc1234"}, bson.M{"$set": bson.M{"id": "1,2,3,4,5,6,7,8,9,10"}}); err != nil {
		t.Fatal(err)
	}
	measure("batch10", 100, false, one)
	if _, err := a.DB.Collection("files").UpdateOne(t.Context(), bson.M{"key": "Abc1234"}, bson.M{"$set": bson.M{"id": "7"}}); err != nil {
		t.Fatal(err)
	}
	put(t, a, "settings", bson.M{"key": "auto_delete", "enabled": true, "minutes": 2})
	put(t, a, "settings", bson.M{"key": "after_delete", "enabled": true, "text": "Done"})
	first := len(f.queue)
	measure("timed", 20, false, one)
	if len(f.queue)-first != 20 {
		t.Fatal("unexpected publication count")
	}
	measure("expiry", 20, false, func(i int) int {
		w := f.queue[first+i]
		f.now = w.At
		return ticketStatus(a, w)
	})
	assertCount(t, a, "tasks", bson.M{"status": "done"}, 20)
	var users []string
	for n := 101; n <= 200; n++ {
		users = append(users, fmt.Sprint(n))
	}
	if _, err := a.DB.Collection("users").DeleteMany(t.Context(), bson.M{}); err != nil {
		t.Fatal(err)
	}
	put(t, a, "users", bson.M{"id": strings.Join(users, ",")})
	put(t, a, "broadcast_drafts", bson.M{"status": "queued", "admin_id": 42, "chat_id": 42, "message_id": 99})
	first = len(f.queue)
	if err := a.bridge(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	measure("broadcast100", 6, false, func(i int) int {
		if len(f.queue) <= first+i {
			t.Fatal("missing continuation")
		}
		w := f.queue[first+i]
		f.now = w.At
		return ticketStatus(a, w)
	})
	assertCount(t, a, "broadcast_recipients", bson.M{"status": "sent"}, 100)
	measure("idle", 1, false, func(int) int { time.Sleep(61 * time.Second); return 204 })
	if commands.Load() != 0 {
		t.Fatal("idle commands")
	}
}
