package store

import (
	"sync"
	"time"
)

// Kind identifies the type held at a key.
type Kind uint8

const (
	KindNone Kind = iota
	KindString
	KindList
	KindSet
	KindHash
	KindZSet
)

func (k Kind) String() string {
	switch k {
	case KindString:
		return "string"
	case KindList:
		return "list"
	case KindSet:
		return "set"
	case KindHash:
		return "hash"
	case KindZSet:
		return "zset"
	default:
		return "none"
	}
}

// value is the internal union held in the keyspace. Exactly one field is set
// according to kind.
type value struct {
	kind   Kind
	str    []byte
	list   *listType
	set    map[string]struct{}
	hash   map[string]string
	zset   *zset
	expire time.Time // zero means no expiry
}

// DB is a single logical database (Redis has 16 by default).
type DB struct {
	mu   sync.RWMutex
	data map[string]*value
}

func NewDB() *DB {
	return &DB{data: make(map[string]*value)}
}

// Lock/Unlock expose the mutex so the command layer can perform compound
// atomic operations across multiple helpers.
func (db *DB) Lock()    { db.mu.Lock() }
func (db *DB) Unlock()  { db.mu.Unlock() }
func (db *DB) RLock()   { db.mu.RLock() }
func (db *DB) RUnlock() { db.mu.RUnlock() }

// expiredLocked reports whether v is past its expiry. Caller holds a lock.
func expired(v *value) bool {
	return !v.expire.IsZero() && time.Now().After(v.expire)
}

// getLive returns the live value at key, lazily evicting if expired. Caller
// must hold at least a read lock; eviction needs a write lock, so callers that
// only hold RLock get a nil for expired keys without mutation.
func (db *DB) getLive(key string) *value {
	v, ok := db.data[key]
	if !ok {
		return nil
	}
	if expired(v) {
		return nil
	}
	return v
}

// evictIfExpired removes the key if expired. Caller holds the write lock.
func (db *DB) evictIfExpired(key string) {
	if v, ok := db.data[key]; ok && expired(v) {
		delete(db.data, key)
	}
}

// TypeOf returns the kind at key, or KindNone.
func (db *DB) TypeOf(key string) Kind {
	db.mu.RLock()
	defer db.mu.RUnlock()
	v := db.getLive(key)
	if v == nil {
		return KindNone
	}
	return v.kind
}

// Exists counts how many of the given keys exist (with multiplicity).
func (db *DB) Exists(keys []string) int64 {
	db.mu.RLock()
	defer db.mu.RUnlock()
	var n int64
	for _, k := range keys {
		if db.getLive(k) != nil {
			n++
		}
	}
	return n
}

// Del deletes keys and returns the count removed.
func (db *DB) Del(keys []string) int64 {
	db.mu.Lock()
	defer db.mu.Unlock()
	var n int64
	for _, k := range keys {
		if v := db.getLive(k); v != nil {
			delete(db.data, k)
			n++
		} else {
			delete(db.data, k) // clear tombstoned expired entry
		}
	}
	return n
}

// Keys returns all live keys (caller filters by pattern).
func (db *DB) Keys() []string {
	db.mu.RLock()
	defer db.mu.RUnlock()
	out := make([]string, 0, len(db.data))
	for k, v := range db.data {
		if !expired(v) {
			out = append(out, k)
		}
	}
	return out
}

// FlushAll clears the database.
func (db *DB) FlushAll() {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.data = make(map[string]*value)
}

// --- expiry ---

// SetExpire sets an absolute expiry on key. Returns false if key is missing.
func (db *DB) SetExpire(key string, at time.Time) bool {
	db.mu.Lock()
	defer db.mu.Unlock()
	v := db.getLive(key)
	if v == nil {
		return false
	}
	v.expire = at
	return true
}

// Persist removes expiry. Returns true if an expiry was removed.
func (db *DB) Persist(key string) bool {
	db.mu.Lock()
	defer db.mu.Unlock()
	v := db.getLive(key)
	if v == nil || v.expire.IsZero() {
		return false
	}
	v.expire = time.Time{}
	return true
}

// TTL returns remaining duration, with ok=false if key missing, and
// hasExpiry=false if key exists but has no TTL.
func (db *DB) TTL(key string) (d time.Duration, ok, hasExpiry bool) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	v := db.getLive(key)
	if v == nil {
		return 0, false, false
	}
	if v.expire.IsZero() {
		return 0, true, false
	}
	return time.Until(v.expire), true, true
}

// RandomKey returns a random live key, or "" if empty.
func (db *DB) RandomKey() string {
	db.mu.RLock()
	defer db.mu.RUnlock()
	for k, v := range db.data {
		if !expired(v) {
			return k
		}
	}
	return ""
}

// Rename moves src to dst. Returns false if src missing.
func (db *DB) Rename(src, dst string) bool {
	db.mu.Lock()
	defer db.mu.Unlock()
	v := db.getLive(src)
	if v == nil {
		return false
	}
	delete(db.data, src)
	db.data[dst] = v
	return true
}

// Size returns the number of live keys.
func (db *DB) Size() int {
	db.mu.RLock()
	defer db.mu.RUnlock()
	n := 0
	for _, v := range db.data {
		if !expired(v) {
			n++
		}
	}
	return n
}
