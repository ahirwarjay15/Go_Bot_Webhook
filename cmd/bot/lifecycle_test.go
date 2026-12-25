package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"strings"

	"sync/atomic"

	"github.com/ahirwarjay15/bot-go/internal/database"
	"time"
)

var (
	serviceReady      atomic.Bool
	databaseReady     atomic.Bool
	pollingReady      atomic.Bool
	pollFailed        atomic.Bool
	recoveringWorkers atomic.Int32
)

func parseLogLevel(raw string) slog.Level {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "DEBUG":
		return slog.LevelDebug
	case "WARN", "WARNING":
		return slog.LevelWarn
	case "ERROR":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func newHealthHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if !serviceReady.Load() || pollFailed.Load() || recoveringWorkers.Load() != 0 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"status":  "starting",
				"service": "Telegram File Bot",
			})
			return
		}
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"status":  "ok",
			"service": "Telegram File Bot",
		})
	}
}

func startHealthServer() *http.Server {
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "10000"
	}
	mux := http.NewServeMux()
	healthHandler := newHealthHandler()
	mux.HandleFunc("/", healthHandler)
	mux.HandleFunc("/health", healthHandler)

	srv := &http.Server{
		Addr:              "0.0.0.0:" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		slog.Info("Health endpoint started", "port", port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("Health server exited", "err", err)
		}
	}()
	return srv
}

func retryDatabaseConnect(ctx context.Context, connect func(context.Context) error, initialDelay, maxDelay time.Duration) error {
	delay := initialDelay
	for {
		if err := connect(ctx); err == nil {
			return nil
		} else {
			if errors.Is(err, database.ErrLegacyStorage) {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			slog.Error("MongoDB unavailable; retrying", "delay", delay, "err", err)
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		delay *= 2
		if delay > maxDelay {
			delay = maxDelay
		}
	}
}

func connectDatabaseWithRetry(ctx context.Context, db *database.Database, initialDelay, maxDelay time.Duration) error {
	return retryDatabaseConnect(ctx, db.Connect, initialDelay, maxDelay)
}

func runWorkerSafely(ctx context.Context, worker func(context.Context) error) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("background worker panic: %v", recovered)
		}
	}()
	return worker(ctx)
}

func superviseWorker(ctx context.Context, name string, restartDelay time.Duration, worker func(context.Context) error) {
	for {
		started := time.Now()
		err := runWorkerSafely(ctx, worker)
		if time.Since(started) > time.Minute {
			restartDelay = 5 * time.Second
		}
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			slog.Error("Background worker crashed; restarting", "worker", name, "restart_delay", restartDelay, "err", err)
		} else {
			slog.Error("Background worker exited unexpectedly; restarting", "worker", name, "restart_delay", restartDelay)
		}
		recoveringWorkers.Add(1)
		timer := time.NewTimer(restartDelay)
		restartDelay = min(5*time.Minute, restartDelay*2)
		select {
		case <-ctx.Done():
			recoveringWorkers.Add(-1)
			timer.Stop()
			return
		case <-timer.C:
		}
		recoveringWorkers.Add(-1)
	}
}

// Before 04:00 the most recent cleanup was yesterday. Include every
// earlier exhausted task so missed runs cannot strand it indefinitely.
func retryCutoff(now time.Time) time.Time {
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if now.Hour() < 4 {
		day = day.AddDate(0, 0, -1)
	}
	return day.UTC()
}
