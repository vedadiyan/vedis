package server

import (
	"strings"
	"sync"

	"github.com/vedadiyan/zenith/store"
)

const numDBs = 16

// Engine holds all server-global state shared across connections.
type Engine struct {
	dbs    []*store.DB
	pubsub *PubSub
	mu     sync.RWMutex
	// startTime, config, etc. could live here.
}

func NewEngine() *Engine {
	e := &Engine{
		dbs:    make([]*store.DB, numDBs),
		pubsub: NewPubSub(),
	}
	for i := range e.dbs {
		e.dbs[i] = store.NewDB()
	}
	return e
}

func (e *Engine) DB(idx int) *store.DB { return e.dbs[idx] }
func (e *Engine) PubSub() *PubSub      { return e.pubsub }

// FlushAll clears every database.
func (e *Engine) FlushAll() {
	for _, db := range e.dbs {
		db.FlushAll()
	}
}

// normalizeCommand uppercases a command name for dispatch.
func normalizeCommand(name string) string {
	return strings.ToUpper(name)
}
