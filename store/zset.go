package store

import "sort"

// zset is a sorted set: a member→score map plus a sorted view computed on
// demand. Real Redis uses a skiplist; for correctness a sorted slice suffices
// and keeps the code legible. Ordering is by score, then lexicographically by
// member, matching Redis semantics.
type zset struct {
	scores map[string]float64
}

func newZSet() *zset { return &zset{scores: make(map[string]float64)} }

// ZMember is a member/score pair.
type ZMember struct {
	Member string
	Score  float64
}

func (db *DB) zsetAt(key string, create bool) (*zset, error) {
	v := db.getLive(key)
	if v == nil {
		if !create {
			return nil, nil
		}
		z := newZSet()
		db.data[key] = &value{kind: KindZSet, zset: z}
		return z, nil
	}
	if v.kind != KindZSet {
		return nil, ErrWrongType
	}
	return v.zset, nil
}

// sorted returns members ordered by (score, member).
func (z *zset) sorted() []ZMember {
	out := make([]ZMember, 0, len(z.scores))
	for m, s := range z.scores {
		out = append(out, ZMember{m, s})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score < out[j].Score
		}
		return out[i].Member < out[j].Member
	})
	return out
}

// ZAddOpts configures ZADD.
type ZAddOpts struct {
	NX, XX, GT, LT, CH bool
}

// ZAdd adds/updates members. Returns count added (or changed if CH).
func (db *DB) ZAdd(key string, members []ZMember, o ZAddOpts) (int64, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	z, err := db.zsetAt(key, true)
	if err != nil {
		return 0, err
	}
	var added, changed int64
	for _, m := range members {
		old, exists := z.scores[m.Member]
		if o.NX && exists {
			continue
		}
		if o.XX && !exists {
			continue
		}
		newScore := m.Score
		if exists {
			if o.GT && newScore <= old {
				continue
			}
			if o.LT && newScore >= old {
				continue
			}
			if newScore != old {
				changed++
			}
		} else {
			added++
		}
		z.scores[m.Member] = newScore
	}
	if len(z.scores) == 0 {
		delete(db.data, key)
	}
	if o.CH {
		return added + changed, nil
	}
	return added, nil
}

// ZScore returns a member's score.
func (db *DB) ZScore(key, member string) (float64, bool, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	v := db.getLive(key)
	if v == nil {
		return 0, false, nil
	}
	if v.kind != KindZSet {
		return 0, false, ErrWrongType
	}
	s, ok := v.zset.scores[member]
	return s, ok, nil
}

// ZIncrBy increments a member's score.
func (db *DB) ZIncrBy(key string, delta float64, member string) (float64, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	z, err := db.zsetAt(key, true)
	if err != nil {
		return 0, err
	}
	z.scores[member] += delta
	return z.scores[member], nil
}

// ZCard returns cardinality.
func (db *DB) ZCard(key string) (int64, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	v := db.getLive(key)
	if v == nil {
		return 0, nil
	}
	if v.kind != KindZSet {
		return 0, ErrWrongType
	}
	return int64(len(v.zset.scores)), nil
}

// ZRem removes members.
func (db *DB) ZRem(key string, members []string) (int64, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	v := db.getLive(key)
	if v == nil {
		return 0, nil
	}
	if v.kind != KindZSet {
		return 0, ErrWrongType
	}
	var removed int64
	for _, m := range members {
		if _, ok := v.zset.scores[m]; ok {
			delete(v.zset.scores, m)
			removed++
		}
	}
	if len(v.zset.scores) == 0 {
		delete(db.data, key)
	}
	return removed, nil
}

// ZRange returns members in [start,stop] by rank, optionally reversed.
func (db *DB) ZRange(key string, start, stop int, rev bool) ([]ZMember, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	v := db.getLive(key)
	if v == nil {
		return []ZMember{}, nil
	}
	if v.kind != KindZSet {
		return nil, ErrWrongType
	}
	all := v.zset.sorted()
	if rev {
		for i, j := 0, len(all)-1; i < j; i, j = i+1, j-1 {
			all[i], all[j] = all[j], all[i]
		}
	}
	n := len(all)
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
		return []ZMember{}, nil
	}
	return all[start : stop+1], nil
}

// ZRangeByScore returns members with min<=score<=max.
func (db *DB) ZRangeByScore(key string, min, max float64, minExcl, maxExcl, rev bool) ([]ZMember, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	v := db.getLive(key)
	if v == nil {
		return []ZMember{}, nil
	}
	if v.kind != KindZSet {
		return nil, ErrWrongType
	}
	all := v.zset.sorted()
	out := make([]ZMember, 0)
	for _, m := range all {
		if minExcl && m.Score <= min {
			continue
		}
		if !minExcl && m.Score < min {
			continue
		}
		if maxExcl && m.Score >= max {
			continue
		}
		if !maxExcl && m.Score > max {
			continue
		}
		out = append(out, m)
	}
	if rev {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out, nil
}

// ZRank returns the 0-based rank of a member.
func (db *DB) ZRank(key, member string, rev bool) (int64, bool, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	v := db.getLive(key)
	if v == nil {
		return 0, false, nil
	}
	if v.kind != KindZSet {
		return 0, false, ErrWrongType
	}
	all := v.zset.sorted()
	for i, m := range all {
		if m.Member == member {
			if rev {
				return int64(len(all) - 1 - i), true, nil
			}
			return int64(i), true, nil
		}
	}
	return 0, false, nil
}

// ZCount counts members with min<=score<=max.
func (db *DB) ZCount(key string, min, max float64) (int64, error) {
	members, err := db.ZRangeByScore(key, min, max, false, false, false)
	if err != nil {
		return 0, err
	}
	return int64(len(members)), nil
}
