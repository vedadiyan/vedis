package store

import (
	"errors"
	"strconv"
	"time"
)

// ErrWrongType mirrors Redis's WRONGTYPE error condition.
var ErrWrongType = errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")

// ErrNotInteger mirrors Redis's non-integer error.
var ErrNotInteger = errors.New("ERR value is not an integer or out of range")

// ErrNotFloat mirrors Redis's non-float error.
var ErrNotFloat = errors.New("ERR value is not a valid float")

// SetOpts configures SET behavior.
type SetOpts struct {
	NX, XX  bool
	KeepTTL bool
	Expire  time.Time // zero = no expiry change unless KeepTTL false
	Get     bool
}

// Get returns the string at key.
func (db *DB) Get(key string) ([]byte, bool, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	v := db.getLive(key)
	if v == nil {
		return nil, false, nil
	}
	if v.kind != KindString {
		return nil, false, ErrWrongType
	}
	return v.str, true, nil
}

// Set stores a string with options. Returns the old value if Get requested.
func (db *DB) Set(key string, val []byte, o SetOpts) (old []byte, hadOld bool, set bool, err error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.evictIfExpired(key)
	cur, exists := db.data[key]
	if exists && cur.kind != KindString && o.Get {
		return nil, false, false, ErrWrongType
	}
	if exists {
		old, hadOld = cur.str, true
	}
	if o.NX && exists {
		return old, hadOld, false, nil
	}
	if o.XX && !exists {
		return old, hadOld, false, nil
	}
	nv := &value{kind: KindString, str: val}
	if o.KeepTTL && exists {
		nv.expire = cur.expire
	} else if !o.Expire.IsZero() {
		nv.expire = o.Expire
	}
	db.data[key] = nv
	return old, hadOld, true, nil
}

// Append appends to a string, creating it if absent. Returns new length.
func (db *DB) Append(key string, val []byte) (int64, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	v := db.getLive(key)
	if v == nil {
		db.data[key] = &value{kind: KindString, str: append([]byte{}, val...)}
		return int64(len(val)), nil
	}
	if v.kind != KindString {
		return 0, ErrWrongType
	}
	v.str = append(v.str, val...)
	return int64(len(v.str)), nil
}

// IncrBy increments the integer at key by delta.
func (db *DB) IncrBy(key string, delta int64) (int64, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	v := db.getLive(key)
	if v == nil {
		db.data[key] = &value{kind: KindString, str: []byte(strconv.FormatInt(delta, 10))}
		return delta, nil
	}
	if v.kind != KindString {
		return 0, ErrWrongType
	}
	n, err := strconv.ParseInt(string(v.str), 10, 64)
	if err != nil {
		return 0, ErrNotInteger
	}
	n += delta
	v.str = []byte(strconv.FormatInt(n, 10))
	return n, nil
}

// IncrByFloat increments the float at key by delta.
func (db *DB) IncrByFloat(key string, delta float64) (float64, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	v := db.getLive(key)
	if v == nil {
		s := strconv.FormatFloat(delta, 'f', -1, 64)
		db.data[key] = &value{kind: KindString, str: []byte(s)}
		return delta, nil
	}
	if v.kind != KindString {
		return 0, ErrWrongType
	}
	f, err := strconv.ParseFloat(string(v.str), 64)
	if err != nil {
		return 0, ErrNotFloat
	}
	f += delta
	v.str = []byte(strconv.FormatFloat(f, 'f', -1, 64))
	return f, nil
}

// StrLen returns the length of the string at key.
func (db *DB) StrLen(key string) (int64, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	v := db.getLive(key)
	if v == nil {
		return 0, nil
	}
	if v.kind != KindString {
		return 0, ErrWrongType
	}
	return int64(len(v.str)), nil
}

// GetRange returns a substring with Redis-style negative indexing.
func (db *DB) GetRange(key string, start, end int) ([]byte, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	v := db.getLive(key)
	if v == nil {
		return []byte{}, nil
	}
	if v.kind != KindString {
		return nil, ErrWrongType
	}
	s := v.str
	n := len(s)
	if n == 0 {
		return []byte{}, nil
	}
	if start < 0 {
		start = n + start
	}
	if end < 0 {
		end = n + end
	}
	if start < 0 {
		start = 0
	}
	if end >= n {
		end = n - 1
	}
	if start > end || start >= n {
		return []byte{}, nil
	}
	return s[start : end+1], nil
}
