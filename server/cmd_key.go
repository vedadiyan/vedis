package server

import (
	"path/filepath"
	"strconv"
	"time"

	"github.com/vedadiyan/zenith/store"
)

func cmdDel(c *Conn, args []string) {
	c.w.Int(c.db().Del(args[1:]))
}

func cmdExists(c *Conn, args []string) {
	c.w.Int(c.db().Exists(args[1:]))
}

func cmdType(c *Conn, args []string) {
	c.w.Simple(c.db().TypeOf(args[1]).String())
}

func cmdKeys(c *Conn, args []string) {
	pattern := args[1]
	all := c.db().Keys()
	var matched []string
	for _, k := range all {
		if ok, _ := filepath.Match(pattern, k); ok || pattern == "*" {
			matched = append(matched, k)
		}
	}
	c.w.StringArray(matched)
}

func cmdRandomKey(c *Conn, args []string) {
	k := c.db().RandomKey()
	if k == "" {
		c.w.NullBulk()
		return
	}
	c.w.Bulk(k)
}

func cmdRename(c *Conn, args []string) {
	if !c.db().Rename(args[1], args[2]) {
		c.w.Error("ERR no such key")
		return
	}
	c.w.Simple("OK")
}

func cmdRenameNX(c *Conn, args []string) {
	if c.db().Exists([]string{args[2]}) > 0 {
		c.w.Int(0)
		return
	}
	if !c.db().Rename(args[1], args[2]) {
		c.w.Error("ERR no such key")
		return
	}
	c.w.Int(1)
}

// --- expiry ---

func expireGeneric(c *Conn, key string, at time.Time) {
	if c.db().SetExpire(key, at) {
		c.w.Int(1)
	} else {
		c.w.Int(0)
	}
}

func cmdExpire(c *Conn, args []string) {
	secs, err := strconv.ParseInt(args[2], 10, 64)
	if err != nil {
		c.w.Error("ERR value is not an integer or out of range")
		return
	}
	expireGeneric(c, args[1], time.Now().Add(time.Duration(secs)*time.Second))
}

func cmdPExpire(c *Conn, args []string) {
	ms, err := strconv.ParseInt(args[2], 10, 64)
	if err != nil {
		c.w.Error("ERR value is not an integer or out of range")
		return
	}
	expireGeneric(c, args[1], time.Now().Add(time.Duration(ms)*time.Millisecond))
}

func cmdExpireAt(c *Conn, args []string) {
	ts, err := strconv.ParseInt(args[2], 10, 64)
	if err != nil {
		c.w.Error("ERR value is not an integer or out of range")
		return
	}
	expireGeneric(c, args[1], time.Unix(ts, 0))
}

func cmdPExpireAt(c *Conn, args []string) {
	ts, err := strconv.ParseInt(args[2], 10, 64)
	if err != nil {
		c.w.Error("ERR value is not an integer or out of range")
		return
	}
	expireGeneric(c, args[1], time.UnixMilli(ts))
}

func cmdTTL(c *Conn, args []string) {
	d, ok, hasExp := c.db().TTL(args[1])
	if !ok {
		c.w.Int(-2)
		return
	}
	if !hasExp {
		c.w.Int(-1)
		return
	}
	c.w.Int(int64(d.Seconds() + 0.5))
}

func cmdPTTL(c *Conn, args []string) {
	d, ok, hasExp := c.db().TTL(args[1])
	if !ok {
		c.w.Int(-2)
		return
	}
	if !hasExp {
		c.w.Int(-1)
		return
	}
	c.w.Int(d.Milliseconds())
}

func cmdPersist(c *Conn, args []string) {
	if c.db().Persist(args[1]) {
		c.w.Int(1)
	} else {
		c.w.Int(0)
	}
}

// cmdScan implements a minimal SCAN: it ignores the cursor and returns all keys
// in one pass with cursor 0. This satisfies clients that iterate until the
// cursor returns to 0. MATCH and COUNT are parsed; COUNT is advisory.
func cmdScan(c *Conn, args []string) {
	pattern := "*"
	for i := 2; i < len(args); i++ {
		switch {
		case eqFold(args[i], "MATCH") && i+1 < len(args):
			pattern = args[i+1]
			i++
		case eqFold(args[i], "COUNT") && i+1 < len(args):
			i++
		case eqFold(args[i], "TYPE") && i+1 < len(args):
			i++
		}
	}
	all := c.db().Keys()
	var matched []string
	for _, k := range all {
		if ok, _ := filepath.Match(pattern, k); ok {
			matched = append(matched, k)
		}
	}
	c.w.ArrayHeader(2)
	c.w.Bulk("0")
	c.w.StringArray(matched)
}

func eqFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if 'a' <= ca && ca <= 'z' {
			ca -= 32
		}
		if 'a' <= cb && cb <= 'z' {
			cb -= 32
		}
		if ca != cb {
			return false
		}
	}
	return true
}

// handleStoreErr writes the appropriate error reply for a store error, returning
// true if an error was handled.
func handleStoreErr(c *Conn, err error) bool {
	if err == nil {
		return false
	}
	if err == store.ErrWrongType {
		c.wrongType()
		return true
	}
	c.w.Error(err.Error())
	return true
}
