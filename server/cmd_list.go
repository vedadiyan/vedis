package server

import "strconv"

func cmdLPush(c *Conn, args []string) { pushGeneric(c, args, true, false) }
func cmdRPush(c *Conn, args []string) { pushGeneric(c, args, false, false) }
func cmdLPushX(c *Conn, args []string) { pushGeneric(c, args, true, true) }
func cmdRPushX(c *Conn, args []string) { pushGeneric(c, args, false, true) }

func pushGeneric(c *Conn, args []string, left, x bool) {
	key := args[1]
	vals := args[2:]
	var n int64
	var err error
	switch {
	case left && x:
		n, err = c.db().LPushX(key, vals)
	case left:
		n, err = c.db().LPush(key, vals)
	case x:
		n, err = c.db().RPushX(key, vals)
	default:
		n, err = c.db().RPush(key, vals)
	}
	if handleStoreErr(c, err) {
		return
	}
	c.w.Int(n)
}

func cmdLPop(c *Conn, args []string) { popGeneric(c, args, true) }
func cmdRPop(c *Conn, args []string) { popGeneric(c, args, false) }

func popGeneric(c *Conn, args []string, left bool) {
	key := args[1]
	count := 1
	hasCount := false
	if len(args) >= 3 {
		n, err := strconv.Atoi(args[2])
		if err != nil || n < 0 {
			c.w.Error("ERR value is out of range, must be positive")
			return
		}
		count = n
		hasCount = true
	}
	var out []string
	var err error
	if left {
		out, err = c.db().LPop(key, count)
	} else {
		out, err = c.db().RPop(key, count)
	}
	if handleStoreErr(c, err) {
		return
	}
	if !hasCount {
		if len(out) == 0 {
			c.w.NullBulk()
			return
		}
		c.w.Bulk(out[0])
		return
	}
	if len(out) == 0 {
		c.w.NullArray()
		return
	}
	c.w.StringArray(out)
}

func cmdLLen(c *Conn, args []string) {
	n, err := c.db().LLen(args[1])
	if handleStoreErr(c, err) {
		return
	}
	c.w.Int(n)
}

func cmdLIndex(c *Conn, args []string) {
	idx, err := strconv.Atoi(args[2])
	if err != nil {
		c.w.Error("ERR value is not an integer or out of range")
		return
	}
	v, ok, serr := c.db().LIndex(args[1], idx)
	if handleStoreErr(c, serr) {
		return
	}
	if !ok {
		c.w.NullBulk()
		return
	}
	c.w.Bulk(v)
}

func cmdLSet(c *Conn, args []string) {
	idx, err := strconv.Atoi(args[2])
	if err != nil {
		c.w.Error("ERR value is not an integer or out of range")
		return
	}
	exists, ok, serr := c.db().LSet(args[1], idx, args[3])
	if handleStoreErr(c, serr) {
		return
	}
	if !exists {
		c.w.Error("ERR no such key")
		return
	}
	if !ok {
		c.w.Error("ERR index out of range")
		return
	}
	c.w.Simple("OK")
}

func cmdLRange(c *Conn, args []string) {
	start, err1 := strconv.Atoi(args[2])
	stop, err2 := strconv.Atoi(args[3])
	if err1 != nil || err2 != nil {
		c.w.Error("ERR value is not an integer or out of range")
		return
	}
	out, err := c.db().LRange(args[1], start, stop)
	if handleStoreErr(c, err) {
		return
	}
	c.w.StringArray(out)
}

func cmdLTrim(c *Conn, args []string) {
	start, err1 := strconv.Atoi(args[2])
	stop, err2 := strconv.Atoi(args[3])
	if err1 != nil || err2 != nil {
		c.w.Error("ERR value is not an integer or out of range")
		return
	}
	if err := c.db().LTrim(args[1], start, stop); handleStoreErr(c, err) {
		return
	}
	c.w.Simple("OK")
}

func cmdLRem(c *Conn, args []string) {
	count, err := strconv.Atoi(args[2])
	if err != nil {
		c.w.Error("ERR value is not an integer or out of range")
		return
	}
	n, serr := c.db().LRem(args[1], count, args[3])
	if handleStoreErr(c, serr) {
		return
	}
	c.w.Int(n)
}
