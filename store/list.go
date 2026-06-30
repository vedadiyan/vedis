package store

import "container/list"

// list wraps container/list to get O(1) push/pop on both ends, which is what
// Redis lists guarantee. Index/range are O(n) walks, matching Redis's own
// linked-list access characteristics for those operations.
type listType struct {
	l *list.List
}

func newList() *listType { return &listType{l: list.New()} }

func (db *DB) listAt(key string, create bool) (*listType, error) {
	v := db.getLive(key)
	if v == nil {
		if !create {
			return nil, nil
		}
		l := newList()
		db.data[key] = &value{kind: KindList, list: l}
		return l, nil
	}
	if v.kind != KindList {
		return nil, ErrWrongType
	}
	return v.list, nil
}

// LPush prepends values. Each value goes to the head, so the last value in
// vals ends up first — matching Redis semantics.
func (db *DB) LPush(key string, vals []string) (int64, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	l, err := db.listAt(key, true)
	if err != nil {
		return 0, err
	}
	for _, val := range vals {
		l.l.PushFront(val)
	}
	return int64(l.l.Len()), nil
}

// RPush appends values.
func (db *DB) RPush(key string, vals []string) (int64, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	l, err := db.listAt(key, true)
	if err != nil {
		return 0, err
	}
	for _, val := range vals {
		l.l.PushBack(val)
	}
	return int64(l.l.Len()), nil
}

func (db *DB) LPushX(key string, vals []string) (int64, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	l, err := db.listAt(key, false)
	if err != nil || l == nil {
		return 0, err
	}
	for _, val := range vals {
		l.l.PushFront(val)
	}
	return int64(l.l.Len()), nil
}

func (db *DB) RPushX(key string, vals []string) (int64, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	l, err := db.listAt(key, false)
	if err != nil || l == nil {
		return 0, err
	}
	for _, val := range vals {
		l.l.PushBack(val)
	}
	return int64(l.l.Len()), nil
}

func (db *DB) LPop(key string, count int) ([]string, error) { return db.pop(key, count, true) }
func (db *DB) RPop(key string, count int) ([]string, error) { return db.pop(key, count, false) }

func (db *DB) pop(key string, count int, head bool) ([]string, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	l, err := db.listAt(key, false)
	if err != nil || l == nil {
		return nil, err
	}
	if count > l.l.Len() {
		count = l.l.Len()
	}
	out := make([]string, 0, count)
	for i := 0; i < count; i++ {
		var e *list.Element
		if head {
			e = l.l.Front()
		} else {
			e = l.l.Back()
		}
		out = append(out, e.Value.(string))
		l.l.Remove(e)
	}
	if l.l.Len() == 0 {
		delete(db.data, key)
	}
	return out, nil
}

func (db *DB) LLen(key string) (int64, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	v := db.getLive(key)
	if v == nil {
		return 0, nil
	}
	if v.kind != KindList {
		return 0, ErrWrongType
	}
	return int64(v.list.l.Len()), nil
}

// elementAt walks to the element at idx (supporting negative indices),
// returning nil if out of range. Caller holds a lock.
func (l *listType) elementAt(idx int) *list.Element {
	n := l.l.Len()
	if idx < 0 {
		idx = n + idx
	}
	if idx < 0 || idx >= n {
		return nil
	}
	// Walk from whichever end is closer.
	if idx <= n/2 {
		e := l.l.Front()
		for i := 0; i < idx; i++ {
			e = e.Next()
		}
		return e
	}
	e := l.l.Back()
	for i := n - 1; i > idx; i-- {
		e = e.Prev()
	}
	return e
}

func (db *DB) LIndex(key string, idx int) (string, bool, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	v := db.getLive(key)
	if v == nil {
		return "", false, nil
	}
	if v.kind != KindList {
		return "", false, ErrWrongType
	}
	e := v.list.elementAt(idx)
	if e == nil {
		return "", false, nil
	}
	return e.Value.(string), true, nil
}

func (db *DB) LSet(key string, idx int, val string) (bool, bool, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	v := db.getLive(key)
	if v == nil {
		return false, false, nil
	}
	if v.kind != KindList {
		return false, false, ErrWrongType
	}
	e := v.list.elementAt(idx)
	if e == nil {
		return true, false, nil
	}
	e.Value = val
	return true, true, nil
}

func (db *DB) LRange(key string, start, stop int) ([]string, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	v := db.getLive(key)
	if v == nil {
		return []string{}, nil
	}
	if v.kind != KindList {
		return nil, ErrWrongType
	}
	n := v.list.l.Len()
	if start < 0 {
		start = n + start
	}
	if stop < 0 {
		stop = n + stop
	}
	if start < 0 {
		start = 0
	}
	if stop >= n {
		stop = n - 1
	}
	if start > stop || start >= n {
		return []string{}, nil
	}
	out := make([]string, 0, stop-start+1)
	e := v.list.elementAt(start)
	for i := start; i <= stop && e != nil; i++ {
		out = append(out, e.Value.(string))
		e = e.Next()
	}
	return out, nil
}

func (db *DB) LTrim(key string, start, stop int) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	v := db.getLive(key)
	if v == nil {
		return nil
	}
	if v.kind != KindList {
		return ErrWrongType
	}
	n := v.list.l.Len()
	if start < 0 {
		start = n + start
	}
	if stop < 0 {
		stop = n + stop
	}
	if start < 0 {
		start = 0
	}
	if stop >= n {
		stop = n - 1
	}
	if start > stop || start >= n {
		delete(db.data, key)
		return nil
	}
	// Remove elements outside [start, stop].
	for i := 0; i < start; i++ {
		v.list.l.Remove(v.list.l.Front())
	}
	remaining := stop - start + 1
	for v.list.l.Len() > remaining {
		v.list.l.Remove(v.list.l.Back())
	}
	return nil
}

func (db *DB) LRem(key string, count int, val string) (int64, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	v := db.getLive(key)
	if v == nil {
		return 0, nil
	}
	if v.kind != KindList {
		return 0, ErrWrongType
	}
	var removed int64
	limit := count
	if limit < 0 {
		limit = -limit
	}
	if count >= 0 {
		// Head to tail.
		e := v.list.l.Front()
		for e != nil {
			next := e.Next()
			if e.Value.(string) == val {
				v.list.l.Remove(e)
				removed++
				if count > 0 && removed >= int64(limit) {
					break
				}
			}
			e = next
		}
	} else {
		// Tail to head.
		e := v.list.l.Back()
		for e != nil {
			prev := e.Prev()
			if e.Value.(string) == val {
				v.list.l.Remove(e)
				removed++
				if removed >= int64(limit) {
					break
				}
			}
			e = prev
		}
	}
	if v.list.l.Len() == 0 {
		delete(db.data, key)
	}
	return removed, nil
}
