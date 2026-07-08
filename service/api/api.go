// Package api implements the WASAText REST API layer.
// It exposes a Router interface that wires HTTP routes to handler functions,
// each of which delegates business logic to the database.AppDatabase interface.
package api

import (
	"errors"
	"net/http"
	"wasatext/service/database"

	"github.com/julienschmidt/httprouter"
	"github.com/sirupsen/logrus"
)

// Config holds the dependencies required to create a new API Router.
type Config struct {
	Logger   logrus.FieldLogger
	Database database.AppDatabase
}

// Router is the public interface of the API package.
// Handler() returns the net/http-compatible handler that serves all API routes.
// Close() is called on graceful shutdown to release any resources.
type Router interface {
	Handler() http.Handler
	Close() error
}

// New validates the config and returns a new Router instance.
// It uses httprouter for zero-allocation route matching.
func New(cfg Config) (Router, error) {
	if cfg.Logger == nil {
		return nil, errors.New("logger is required")
	}
	if cfg.Database == nil {
		return nil, errors.New("database is required")
	}

	router := httprouter.New()
	// Disable automatic redirects so that the API behaves predictably
	// regardless of whether the client includes a trailing slash.
	router.RedirectTrailingSlash = false
	router.RedirectFixedPath = false

	return &_router{
		router:     router,
		baseLogger: cfg.Logger,
		db:         cfg.Database,
	}, nil
}

// _router is the private implementation of the Router interface.
// All handler methods are attached to this struct so they share the same
// logger and database handle without globals.
type _router struct {
	router     *httprouter.Router
	baseLogger logrus.FieldLogger
	db         database.AppDatabase
}
