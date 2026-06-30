package server

import (
	"net"
	"sync"
	"sync/atomic"

	"github.com/vedadiyan/zenith/resp"
	"github.com/vedadiyan/zenith/store"
)

var connCounter uint64

// Conn is the per-connection state and the unit the command handlers operate on.
type Conn struct {
	engine *Engine
	netc   net.Conn
	r      *resp.Reader
	w      *resp.Writer
	wmu    sync.Mutex // guards concurrent writes (pubsub delivery vs replies)

	connID uint64
	dbIdx  int
	name   string

	// transaction state
	inMulti  bool
	queued   [][]string
	multiErr bool
	watching map[string]struct{}

	// pubsub
	subscribed  map[string]struct{}
	psubscribed map[string]struct{}
	closed      atomic.Bool
}

func newConn(e *Engine, nc net.Conn) *Conn {
	return &Conn{
		engine:      e,
		netc:        nc,
		r:           resp.NewReader(nc),
		w:           resp.NewWriter(nc),
		connID:      atomic.AddUint64(&connCounter, 1),
		subscribed:  make(map[string]struct{}),
		psubscribed: make(map[string]struct{}),
		watching:    make(map[string]struct{}),
	}
}

func (c *Conn) db() *store.DB { return c.engine.DB(c.dbIdx) }

// id implements subscriber.
func (c *Conn) id() uint64 { return c.connID }

// deliver implements subscriber for channel messages.
func (c *Conn) deliver(kind, channel, payload string) {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	c.w.PushHeader(3)
	c.w.Bulk("message")
	c.w.Bulk(channel)
	c.w.Bulk(payload)
	c.w.Flush()
}

// deliverPattern implements subscriber for pattern messages.
func (c *Conn) deliverPattern(pattern, channel, payload string) {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	c.w.PushHeader(4)
	c.w.Bulk("pmessage")
	c.w.Bulk(pattern)
	c.w.Bulk(channel)
	c.w.Bulk(payload)
	c.w.Flush()
}

// inSubscribeMode reports whether the connection is in pub/sub mode, where only
// a restricted command set is allowed (RESP2 semantics).
func (c *Conn) inSubscribeMode() bool {
	return len(c.subscribed) > 0 || len(c.psubscribed) > 0
}

// serve runs the per-connection read/dispatch loop.
func (c *Conn) serve() {
	defer func() {
		c.closed.Store(true)
		c.engine.PubSub().RemoveAll(c)
		c.netc.Close()
	}()
	for {
		args, err := c.r.ReadCommand()
		if err != nil {
			return
		}
		if len(args) == 0 {
			continue
		}
		c.dispatch(args)
		c.wmu.Lock()
		ferr := c.w.Flush()
		c.wmu.Unlock()
		if ferr != nil {
			return
		}
	}
}
