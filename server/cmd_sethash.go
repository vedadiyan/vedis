package server

import "strconv"

func cmdSAdd(c *Conn, args []string) {
	n, err := c.db().SAdd(args[1], args[2:])
	if handleStoreErr(c, err) {
		return
	}
	c.w.Int(n)
}

func cmdSRem(c *Conn, args []string) {
	n, err := c.db().SRem(args[1], args[2:])
	if handleStoreErr(c, err) {
		return
	}
	c.w.Int(n)
}

func cmdSIsMember(c *Conn, args []string) {
	ok, err := c.db().SIsMember(args[1], args[2])
	if handleStoreErr(c, err) {
		return
	}
	if ok {
		c.w.Int(1)
	} else {
		c.w.Int(0)
	}
}

func cmdSCard(c *Conn, args []string) {
	n, err := c.db().SCard(args[1])
	if handleStoreErr(c, err) {
		return
	}
	c.w.Int(n)
}

func cmdSMembers(c *Conn, args []string) {
	out, err := c.db().SMembers(args[1])
	if handleStoreErr(c, err) {
		return
	}
	c.w.SetHeader(len(out))
	for _, m := range out {
		c.w.Bulk(m)
	}
}

func cmdSPop(c *Conn, args []string) {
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
	out, err := c.db().SPop(args[1], count)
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
	c.w.SetHeader(len(out))
	for _, m := range out {
		c.w.Bulk(m)
	}
}

func cmdSRandMember(c *Conn, args []string) {
	count := 0
	hasCount := false
	if len(args) >= 3 {
		n, err := strconv.Atoi(args[2])
		if err != nil {
			c.w.Error("ERR value is not an integer or out of range")
			return
		}
		count = n
		hasCount = true
	}
	out, err := c.db().SRandMember(args[1], count, hasCount)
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
	c.w.ArrayHeader(len(out))
	for _, m := range out {
		c.w.Bulk(m)
	}
}

func cmdSUnion(c *Conn, args []string) { out, err := c.db().SUnion(args[1:]); setOpReply(c, out, err) }
func cmdSInter(c *Conn, args []string) { out, err := c.db().SInter(args[1:]); setOpReply(c, out, err) }
func cmdSDiff(c *Conn, args []string)  { out, err := c.db().SDiff(args[1:]); setOpReply(c, out, err) }

func setOpReply(c *Conn, out []string, err error) {
	if handleStoreErr(c, err) {
		return
	}
	c.w.SetHeader(len(out))
	for _, m := range out {
		c.w.Bulk(m)
	}
}

// --- hash ---

func cmdHSet(c *Conn, args []string) {
	rest := args[2:]
	if len(rest)%2 != 0 {
		c.w.Error("ERR wrong number of arguments for 'hset' command")
		return
	}
	pairs := make([][2]string, 0, len(rest)/2)
	for i := 0; i < len(rest); i += 2 {
		pairs = append(pairs, [2]string{rest[i], rest[i+1]})
	}
	n, err := c.db().HSet(args[1], pairs)
	if handleStoreErr(c, err) {
		return
	}
	// HMSET returns OK; HSET returns the count. Distinguish by command name.
	if eqFold(args[0], "HMSET") {
		c.w.Simple("OK")
		return
	}
	c.w.Int(n)
}

func cmdHSetNX(c *Conn, args []string) {
	ok, err := c.db().HSetNX(args[1], args[2], args[3])
	if handleStoreErr(c, err) {
		return
	}
	if ok {
		c.w.Int(1)
	} else {
		c.w.Int(0)
	}
}

func cmdHGet(c *Conn, args []string) {
	v, ok, err := c.db().HGet(args[1], args[2])
	if handleStoreErr(c, err) {
		return
	}
	if !ok {
		c.w.NullBulk()
		return
	}
	c.w.Bulk(v)
}

func cmdHMGet(c *Conn, args []string) {
	out, err := c.db().HMGet(args[1], args[2:])
	if handleStoreErr(c, err) {
		return
	}
	c.w.ArrayHeader(len(out))
	for _, r := range out {
		if r.OK {
			c.w.Bulk(r.Val)
		} else {
			c.w.NullBulk()
		}
	}
}

func cmdHDel(c *Conn, args []string) {
	n, err := c.db().HDel(args[1], args[2:])
	if handleStoreErr(c, err) {
		return
	}
	c.w.Int(n)
}

func cmdHLen(c *Conn, args []string) {
	n, err := c.db().HLen(args[1])
	if handleStoreErr(c, err) {
		return
	}
	c.w.Int(n)
}

func cmdHExists(c *Conn, args []string) {
	ok, err := c.db().HExists(args[1], args[2])
	if handleStoreErr(c, err) {
		return
	}
	if ok {
		c.w.Int(1)
	} else {
		c.w.Int(0)
	}
}

func cmdHGetAll(c *Conn, args []string) {
	pairs, err := c.db().HGetAll(args[1])
	if handleStoreErr(c, err) {
		return
	}
	c.w.MapHeader(len(pairs))
	for _, p := range pairs {
		c.w.Bulk(p[0])
		c.w.Bulk(p[1])
	}
}

func cmdHKeys(c *Conn, args []string) {
	out, err := c.db().HKeys(args[1])
	if handleStoreErr(c, err) {
		return
	}
	c.w.StringArray(out)
}

func cmdHVals(c *Conn, args []string) {
	out, err := c.db().HVals(args[1])
	if handleStoreErr(c, err) {
		return
	}
	c.w.StringArray(out)
}
