package server

import (
	"strconv"
	"time"

	"github.com/vedadiyan/zenith/store"
)

func cmdSet(c *Conn, args []string) {
	key, val := args[1], args[2]
	var o store.SetOpts
	for i := 3; i < len(args); i++ {
		switch {
		case eqFold(args[i], "NX"):
			o.NX = true
		case eqFold(args[i], "XX"):
			o.XX = true
		case eqFold(args[i], "GET"):
			o.Get = true
		case eqFold(args[i], "KEEPTTL"):
			o.KeepTTL = true
		case eqFold(args[i], "EX") && i+1 < len(args):
			n, err := strconv.ParseInt(args[i+1], 10, 64)
			if err != nil {
				c.w.Error("ERR value is not an integer or out of range")
				return
			}
			o.Expire = time.Now().Add(time.Duration(n) * time.Second)
			i++
		case eqFold(args[i], "PX") && i+1 < len(args):
			n, err := strconv.ParseInt(args[i+1], 10, 64)
			if err != nil {
				c.w.Error("ERR value is not an integer or out of range")
				return
			}
			o.Expire = time.Now().Add(time.Duration(n) * time.Millisecond)
			i++
		case eqFold(args[i], "EXAT") && i+1 < len(args):
			n, _ := strconv.ParseInt(args[i+1], 10, 64)
			o.Expire = time.Unix(n, 0)
			i++
		case eqFold(args[i], "PXAT") && i+1 < len(args):
			n, _ := strconv.ParseInt(args[i+1], 10, 64)
			o.Expire = time.UnixMilli(n)
			i++
		default:
			c.w.Error("ERR syntax error")
			return
		}
	}
	old, hadOld, set, err := c.db().Set(key, []byte(val), o)
	if handleStoreErr(c, err) {
		return
	}
	if o.Get {
		if hadOld {
			c.w.Bulk(string(old))
		} else {
			c.w.NullBulk()
		}
		return
	}
	if !set {
		c.w.NullBulk()
		return
	}
	c.w.Simple("OK")
}

func cmdGet(c *Conn, args []string) {
	v, ok, err := c.db().Get(args[1])
	if handleStoreErr(c, err) {
		return
	}
	if !ok {
		c.w.NullBulk()
		return
	}
	c.w.Bulk(string(v))
}

func cmdGetSet(c *Conn, args []string) {
	old, hadOld, _, err := c.db().Set(args[1], []byte(args[2]), store.SetOpts{Get: true})
	if handleStoreErr(c, err) {
		return
	}
	if hadOld {
		c.w.Bulk(string(old))
	} else {
		c.w.NullBulk()
	}
}

func cmdGetDel(c *Conn, args []string) {
	v, ok, err := c.db().Get(args[1])
	if handleStoreErr(c, err) {
		return
	}
	if !ok {
		c.w.NullBulk()
		return
	}
	c.db().Del([]string{args[1]})
	c.w.Bulk(string(v))
}

func cmdSetNX(c *Conn, args []string) {
	_, _, set, err := c.db().Set(args[1], []byte(args[2]), store.SetOpts{NX: true})
	if handleStoreErr(c, err) {
		return
	}
	if set {
		c.w.Int(1)
	} else {
		c.w.Int(0)
	}
}

func cmdSetEX(c *Conn, args []string) {
	secs, err := strconv.ParseInt(args[2], 10, 64)
	if err != nil || secs <= 0 {
		c.w.Error("ERR invalid expire time in 'setex' command")
		return
	}
	_, _, _, serr := c.db().Set(args[1], []byte(args[3]),
		store.SetOpts{Expire: time.Now().Add(time.Duration(secs) * time.Second)})
	if handleStoreErr(c, serr) {
		return
	}
	c.w.Simple("OK")
}

func cmdPSetEX(c *Conn, args []string) {
	ms, err := strconv.ParseInt(args[2], 10, 64)
	if err != nil || ms <= 0 {
		c.w.Error("ERR invalid expire time in 'psetex' command")
		return
	}
	_, _, _, serr := c.db().Set(args[1], []byte(args[3]),
		store.SetOpts{Expire: time.Now().Add(time.Duration(ms) * time.Millisecond)})
	if handleStoreErr(c, serr) {
		return
	}
	c.w.Simple("OK")
}

func cmdMSet(c *Conn, args []string) {
	if len(args)%2 != 1 {
		c.w.Error("ERR wrong number of arguments for 'mset' command")
		return
	}
	for i := 1; i < len(args); i += 2 {
		c.db().Set(args[i], []byte(args[i+1]), store.SetOpts{})
	}
	c.w.Simple("OK")
}

func cmdMSetNX(c *Conn, args []string) {
	if len(args)%2 != 1 {
		c.w.Error("ERR wrong number of arguments for 'msetnx' command")
		return
	}
	keys := make([]string, 0)
	for i := 1; i < len(args); i += 2 {
		keys = append(keys, args[i])
	}
	if c.db().Exists(keys) > 0 {
		c.w.Int(0)
		return
	}
	for i := 1; i < len(args); i += 2 {
		c.db().Set(args[i], []byte(args[i+1]), store.SetOpts{})
	}
	c.w.Int(1)
}

func cmdMGet(c *Conn, args []string) {
	c.w.ArrayHeader(len(args) - 1)
	for _, k := range args[1:] {
		v, ok, err := c.db().Get(k)
		if err != nil || !ok {
			c.w.NullBulk()
			continue
		}
		c.w.Bulk(string(v))
	}
}

func cmdAppend(c *Conn, args []string) {
	n, err := c.db().Append(args[1], []byte(args[2]))
	if handleStoreErr(c, err) {
		return
	}
	c.w.Int(n)
}

func cmdStrLen(c *Conn, args []string) {
	n, err := c.db().StrLen(args[1])
	if handleStoreErr(c, err) {
		return
	}
	c.w.Int(n)
}

func cmdIncr(c *Conn, args []string) { incrByGeneric(c, args[1], 1) }
func cmdDecr(c *Conn, args []string) { incrByGeneric(c, args[1], -1) }

func cmdIncrBy(c *Conn, args []string) {
	n, err := strconv.ParseInt(args[2], 10, 64)
	if err != nil {
		c.w.Error("ERR value is not an integer or out of range")
		return
	}
	incrByGeneric(c, args[1], n)
}

func cmdDecrBy(c *Conn, args []string) {
	n, err := strconv.ParseInt(args[2], 10, 64)
	if err != nil {
		c.w.Error("ERR value is not an integer or out of range")
		return
	}
	incrByGeneric(c, args[1], -n)
}

func incrByGeneric(c *Conn, key string, delta int64) {
	n, err := c.db().IncrBy(key, delta)
	if handleStoreErr(c, err) {
		return
	}
	c.w.Int(n)
}

func cmdIncrByFloat(c *Conn, args []string) {
	f, err := strconv.ParseFloat(args[2], 64)
	if err != nil {
		c.w.Error("ERR value is not a valid float")
		return
	}
	res, serr := c.db().IncrByFloat(args[1], f)
	if handleStoreErr(c, serr) {
		return
	}
	c.w.Bulk(strconv.FormatFloat(res, 'f', -1, 64))
}

func cmdGetRange(c *Conn, args []string) {
	start, err1 := strconv.Atoi(args[2])
	end, err2 := strconv.Atoi(args[3])
	if err1 != nil || err2 != nil {
		c.w.Error("ERR value is not an integer or out of range")
		return
	}
	b, err := c.db().GetRange(args[1], start, end)
	if handleStoreErr(c, err) {
		return
	}
	c.w.Bulk(string(b))
}

// cmdSetRange overwrites part of the string at key starting at offset.
func cmdSetRange(c *Conn, args []string) {
	offset, err := strconv.Atoi(args[2])
	if err != nil || offset < 0 {
		c.w.Error("ERR offset is out of range")
		return
	}
	cur, _, gerr := c.db().Get(args[1])
	if handleStoreErr(c, gerr) {
		return
	}
	buf := make([]byte, 0)
	buf = append(buf, cur...)
	val := []byte(args[3])
	need := offset + len(val)
	if need > len(buf) {
		grown := make([]byte, need)
		copy(grown, buf)
		buf = grown
	}
	copy(buf[offset:], val)
	c.db().Set(args[1], buf, store.SetOpts{KeepTTL: true})
	c.w.Int(int64(len(buf)))
}
