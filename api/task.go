package api

import (
	"github.com/ahirwarjay15/bot-go/entry"
	"net/http"
)

func Task(w http.ResponseWriter, r *http.Request) { entry.Handle(w, r, "task") }
