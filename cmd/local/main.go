package main

import (
	"github.com/ahirwarjay15/bot-go/internal/webhook"
	"net/http"
	"os"
	"time"
)

func main() {
	if os.Getenv("BOT_ENV") != "test" {
		panic("export BOT_ENV=test first")
	}
	mux := http.NewServeMux()
	for _, name := range []string{"telegram", "health", "ready", "task", "daily", "recover"} {
		mux.HandleFunc("/api/"+name, func(w http.ResponseWriter, r *http.Request) { webhook.Handle(w, r, name) })
	}
	s := http.Server{Addr: "127.0.0.1:8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	panic(s.ListenAndServe())
}
