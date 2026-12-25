// Package entry keeps Vercel's generated module outside the internal boundary.
package entry

import (
	"github.com/ahirwarjay15/bot-go/internal/webhook"
	"net/http"
)

func Handle(w http.ResponseWriter, r *http.Request, route string) { webhook.Handle(w, r, route) }
