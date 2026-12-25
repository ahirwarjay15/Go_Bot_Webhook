package api

import (
	"github.com/ahirwarjay15/bot-go/entry"
	"net/http"
)

func Daily(w http.ResponseWriter, r *http.Request) { entry.Handle(w, r, "daily") }
