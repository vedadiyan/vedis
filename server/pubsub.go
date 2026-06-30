package server

import (
	"sync"

	"path/filepath"
)

// subscriber is anything that can receive a published message. Concretely it's
// a connection; we use an interface to avoid an import cycle.
type subscriber interface {
	deliver(kind, channel, payload string) // kind: "message"
	deliverPattern(pattern, channel, payload string)
	id() uint64
}

// PubSub tracks channel and pattern subscriptions.
type PubSub struct {
	mu       sync.RWMutex
	channels map[string]map[uint64]subscriber
	patterns map[string]map[uint64]subscriber
}

func NewPubSub() *PubSub {
	return &PubSub{
		channels: make(map[string]map[uint64]subscriber),
		patterns: make(map[string]map[uint64]subscriber),
	}
}

// Subscribe adds s to a channel. Returns the subscriber's total channel count.
func (ps *PubSub) Subscribe(ch string, s subscriber) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if ps.channels[ch] == nil {
		ps.channels[ch] = make(map[uint64]subscriber)
	}
	ps.channels[ch][s.id()] = s
}

func (ps *PubSub) Unsubscribe(ch string, s subscriber) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if m := ps.channels[ch]; m != nil {
		delete(m, s.id())
		if len(m) == 0 {
			delete(ps.channels, ch)
		}
	}
}

func (ps *PubSub) PSubscribe(pat string, s subscriber) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if ps.patterns[pat] == nil {
		ps.patterns[pat] = make(map[uint64]subscriber)
	}
	ps.patterns[pat][s.id()] = s
}

func (ps *PubSub) PUnsubscribe(pat string, s subscriber) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if m := ps.patterns[pat]; m != nil {
		delete(m, s.id())
		if len(m) == 0 {
			delete(ps.patterns, pat)
		}
	}
}

// RemoveAll drops every subscription for s (used on disconnect).
func (ps *PubSub) RemoveAll(s subscriber) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	for ch, m := range ps.channels {
		delete(m, s.id())
		if len(m) == 0 {
			delete(ps.channels, ch)
		}
	}
	for pat, m := range ps.patterns {
		delete(m, s.id())
		if len(m) == 0 {
			delete(ps.patterns, pat)
		}
	}
}

// Publish delivers a message to channel subscribers and matching pattern
// subscribers. Returns the number of clients that received it.
func (ps *PubSub) Publish(ch, payload string) int {
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	var n int
	for _, s := range ps.channels[ch] {
		s.deliver("message", ch, payload)
		n++
	}
	for pat, subs := range ps.patterns {
		if ok, _ := filepath.Match(pat, ch); ok {
			for _, s := range subs {
				s.deliverPattern(pat, ch, payload)
				n++
			}
		}
	}
	return n
}

// (pattern delivery is part of the subscriber interface above)
