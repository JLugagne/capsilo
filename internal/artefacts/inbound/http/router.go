// Package http is the artefacts context's HTTP inbound adapter.
package http

import (
	"net/http"

	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/commands"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/converters"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/queries"
	"github.com/gorilla/mux"
)

type App interface {
	commands.App
	queries.App
}

func SetupRouter(api *mux.Router, a App, requireUser func(http.Handler) http.Handler, urlBuilder converters.RenderURLBuilder) {
	protected := api.NewRoute().Subrouter()
	protected.Use(mux.MiddlewareFunc(requireUser))
	commands.SetupRouter(protected, a, urlBuilder)
	queries.SetupRouter(protected, a, urlBuilder)
}
