package store

func (db *DB) setAt(key string, create bool) (map[string]struct{}, error) {
	v := db.getLive(key)
	if v == nil {
		if !create {
			return nil, nil
		}
		m := make(map[string]struct{})
		db.data[key] = &value{kind: KindSet, set: m}
		return m, nil
	}
	if v.kind != KindSet {
		return nil, ErrWrongType
	}
	return v.set, nil
}

// SAdd adds members, returning the count newly added.
func (db *DB) SAdd(key string, members []string) (int64, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	m, err := db.setAt(key, true)
	if err != nil {
		return 0, err
	}
	var added int64
	for _, mem := range members {
		if _, ok := m[mem]; !ok {
			m[mem] = struct{}{}
			added++
		}
	}
	return added, nil
}

// SRem removes members, returning the count removed.
func (db *DB) SRem(key string, members []string) (int64, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	m, err := db.setAt(key, false)
	if err != nil || m == nil {
		return 0, err
	}
	var removed int64
	for _, mem := range members {
		if _, ok := m[mem]; ok {
			delete(m, mem)
			removed++
		}
	}
	if len(m) == 0 {
		delete(db.data, key)
	}
	return removed, nil
}

// SIsMember reports membership.
func (db *DB) SIsMember(key, member string) (bool, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	v := db.getLive(key)
	if v == nil {
		return false, nil
	}
	if v.kind != KindSet {
		return false, ErrWrongType
	}
	_, ok := v.set[member]
	return ok, nil
}

// SCard returns the cardinality.
func (db *DB) SCard(key string) (int64, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	v := db.getLive(key)
	if v == nil {
		return 0, nil
	}
	if v.kind != KindSet {
		return 0, ErrWrongType
	}
	return int64(len(v.set)), nil
}

// SMembers returns all members.
func (db *DB) SMembers(key string) ([]string, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	v := db.getLive(key)
	if v == nil {
		return []string{}, nil
	}
	if v.kind != KindSet {
		return nil, ErrWrongType
	}
	out := make([]string, 0, len(v.set))
	for mem := range v.set {
		out = append(out, mem)
	}
	return out, nil
}

// SPop removes and returns up to count random members.
func (db *DB) SPop(key string, count int) ([]string, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	v := db.getLive(key)
	if v == nil {
		return nil, nil
	}
	if v.kind != KindSet {
		return nil, ErrWrongType
	}
	if count > len(v.set) {
		count = len(v.set)
	}
	out := make([]string, 0, count)
	for mem := range v.set {
		if len(out) >= count {
			break
		}
		out = append(out, mem)
		delete(v.set, mem)
	}
	if len(v.set) == 0 {
		delete(db.data, key)
	}
	return out, nil
}

// SRandMember returns up to count random members without removing them. A
// negative count allows repeats and always returns exactly |count| elements.
func (db *DB) SRandMember(key string, count int, hasCount bool) ([]string, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	v := db.getLive(key)
	if v == nil {
		return nil, nil
	}
	if v.kind != KindSet {
		return nil, ErrWrongType
	}
	members := make([]string, 0, len(v.set))
	for mem := range v.set {
		members = append(members, mem)
	}
	if !hasCount {
		if len(members) == 0 {
			return nil, nil
		}
		return members[:1], nil
	}
	if count < 0 {
		// Allow duplicates, return exactly -count items.
		n := -count
		out := make([]string, 0, n)
		if len(members) == 0 {
			return out, nil
		}
		for i := 0; i < n; i++ {
			out = append(out, members[i%len(members)])
		}
		return out, nil
	}
	if count > len(members) {
		count = len(members)
	}
	return members[:count], nil
}

// setUnionInter is shared logic for SUNION/SINTER/SDIFF.
func (db *DB) setOp(keys []string, op string) ([]string, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	sets := make([]map[string]struct{}, 0, len(keys))
	for _, k := range keys {
		v := db.getLive(k)
		if v == nil {
			sets = append(sets, nil)
			continue
		}
		if v.kind != KindSet {
			return nil, ErrWrongType
		}
		sets = append(sets, v.set)
	}
	result := make(map[string]struct{})
	switch op {
	case "union":
		for _, s := range sets {
			for m := range s {
				result[m] = struct{}{}
			}
		}
	case "inter":
		if len(sets) == 0 || sets[0] == nil {
			return []string{}, nil
		}
		for m := range sets[0] {
			inAll := true
			for _, s := range sets[1:] {
				if s == nil {
					inAll = false
					break
				}
				if _, ok := s[m]; !ok {
					inAll = false
					break
				}
			}
			if inAll {
				result[m] = struct{}{}
			}
		}
	case "diff":
		if len(sets) == 0 || sets[0] == nil {
			return []string{}, nil
		}
		for m := range sets[0] {
			inOther := false
			for _, s := range sets[1:] {
				if s == nil {
					continue
				}
				if _, ok := s[m]; ok {
					inOther = true
					break
				}
			}
			if !inOther {
				result[m] = struct{}{}
			}
		}
	}
	out := make([]string, 0, len(result))
	for m := range result {
		out = append(out, m)
	}
	return out, nil
}

func (db *DB) SUnion(keys []string) ([]string, error) { return db.setOp(keys, "union") }
func (db *DB) SInter(keys []string) ([]string, error) { return db.setOp(keys, "inter") }
func (db *DB) SDiff(keys []string) ([]string, error)  { return db.setOp(keys, "diff") }

// --- hash ---

func (db *DB) hashAt(key string, create bool) (map[string]string, error) {
	v := db.getLive(key)
	if v == nil {
		if !create {
			return nil, nil
		}
		h := make(map[string]string)
		db.data[key] = &value{kind: KindHash, hash: h}
		return h, nil
	}
	if v.kind != KindHash {
		return nil, ErrWrongType
	}
	return v.hash, nil
}

// HSet sets field/value pairs, returning the count of new fields.
func (db *DB) HSet(key string, pairs [][2]string) (int64, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	h, err := db.hashAt(key, true)
	if err != nil {
		return 0, err
	}
	var added int64
	for _, p := range pairs {
		if _, ok := h[p[0]]; !ok {
			added++
		}
		h[p[0]] = p[1]
	}
	return added, nil
}

// HSetNX sets a field only if absent.
func (db *DB) HSetNX(key, field, val string) (bool, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	h, err := db.hashAt(key, true)
	if err != nil {
		return false, err
	}
	if _, ok := h[field]; ok {
		return false, nil
	}
	h[field] = val
	return true, nil
}

// HGet returns a field value.
func (db *DB) HGet(key, field string) (string, bool, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	v := db.getLive(key)
	if v == nil {
		return "", false, nil
	}
	if v.kind != KindHash {
		return "", false, ErrWrongType
	}
	val, ok := v.hash[field]
	return val, ok, nil
}

// HMGet returns values for multiple fields (missing → not-ok).
func (db *DB) HMGet(key string, fields []string) ([]struct {
	Val string
	OK  bool
}, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	out := make([]struct {
		Val string
		OK  bool
	}, len(fields))
	v := db.getLive(key)
	if v == nil {
		return out, nil
	}
	if v.kind != KindHash {
		return nil, ErrWrongType
	}
	for i, f := range fields {
		val, ok := v.hash[f]
		out[i].Val, out[i].OK = val, ok
	}
	return out, nil
}

// HDel deletes fields, returning the count removed.
func (db *DB) HDel(key string, fields []string) (int64, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	v := db.getLive(key)
	if v == nil {
		return 0, nil
	}
	if v.kind != KindHash {
		return 0, ErrWrongType
	}
	var removed int64
	for _, f := range fields {
		if _, ok := v.hash[f]; ok {
			delete(v.hash, f)
			removed++
		}
	}
	if len(v.hash) == 0 {
		delete(db.data, key)
	}
	return removed, nil
}

// HLen returns the number of fields.
func (db *DB) HLen(key string) (int64, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	v := db.getLive(key)
	if v == nil {
		return 0, nil
	}
	if v.kind != KindHash {
		return 0, ErrWrongType
	}
	return int64(len(v.hash)), nil
}

// HExists reports field presence.
func (db *DB) HExists(key, field string) (bool, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	v := db.getLive(key)
	if v == nil {
		return false, nil
	}
	if v.kind != KindHash {
		return false, ErrWrongType
	}
	_, ok := v.hash[field]
	return ok, nil
}

// HGetAll returns all field/value pairs flattened.
func (db *DB) HGetAll(key string) ([][2]string, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	v := db.getLive(key)
	if v == nil {
		return nil, nil
	}
	if v.kind != KindHash {
		return nil, ErrWrongType
	}
	out := make([][2]string, 0, len(v.hash))
	for f, val := range v.hash {
		out = append(out, [2]string{f, val})
	}
	return out, nil
}

// HKeys / HVals return field names / values.
func (db *DB) HKeys(key string) ([]string, error) {
	pairs, err := db.HGetAll(key)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(pairs))
	for i, p := range pairs {
		out[i] = p[0]
	}
	return out, nil
}

func (db *DB) HVals(key string) ([]string, error) {
	pairs, err := db.HGetAll(key)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(pairs))
	for i, p := range pairs {
		out[i] = p[1]
	}
	return out, nil
}
