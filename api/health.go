package api

import (
	"github.com/ahirwarjay15/bot-go/entry"
	"net/http"
)

func Health(w http.ResponseWriter, r *http.Request) { entry.Handle(w, r, "health") }
