package server

import (
	"math"
	"strconv"
	"strings"

	"github.com/vedadiyan/zenith/store"
)

func cmdZAdd(c *Conn, args []string) {
	var o store.ZAddOpts
	incr := false
	i := 2
	for ; i < len(args); i++ {
		switch {
		case eqFold(args[i], "NX"):
			o.NX = true
		case eqFold(args[i], "XX"):
			o.XX = true
		case eqFold(args[i], "GT"):
			o.GT = true
		case eqFold(args[i], "LT"):
			o.LT = true
		case eqFold(args[i], "CH"):
			o.CH = true
		case eqFold(args[i], "INCR"):
			incr = true
		default:
			// First non-flag token: start of score/member pairs.
			goto done
		}
	}
done:
	rest := args[i:]

	if incr {
		// ZADD key [opts] INCR score member -> behaves like ZINCRBY.
		if len(rest) != 2 {
			c.w.Error("ERR INCR option supports a single increment-element pair")
			return
		}
		delta, err := parseScore(rest[0])
		if err != nil {
			c.w.Error("ERR value is not a valid float")
			return
		}
		res, serr := c.db().ZIncrBy(args[1], delta, rest[1])
		if handleStoreErr(c, serr) {
			return
		}
		c.w.Double(formatScore(res))
		return
	}

	if len(rest) == 0 || len(rest)%2 != 0 {
		c.w.Error("ERR syntax error")
		return
	}
	members := make([]store.ZMember, 0, len(rest)/2)
	for j := 0; j < len(rest); j += 2 {
		score, err := parseScore(rest[j])
		if err != nil {
			c.w.Error("ERR value is not a valid float")
			return
		}
		members = append(members, store.ZMember{Member: rest[j+1], Score: score})
	}
	n, err := c.db().ZAdd(args[1], members, o)
	if handleStoreErr(c, err) {
		return
	}
	c.w.Int(n)
}

func cmdZScore(c *Conn, args []string) {
	s, ok, err := c.db().ZScore(args[1], args[2])
	if handleStoreErr(c, err) {
		return
	}
	if !ok {
		c.w.NullBulk()
		return
	}
	c.w.Double(formatScore(s))
}

func cmdZIncrBy(c *Conn, args []string) {
	delta, err := parseScore(args[2])
	if err != nil {
		c.w.Error("ERR value is not a valid float")
		return
	}
	res, serr := c.db().ZIncrBy(args[1], delta, args[3])
	if handleStoreErr(c, serr) {
		return
	}
	c.w.Double(formatScore(res))
}

func cmdZCard(c *Conn, args []string) {
	n, err := c.db().ZCard(args[1])
	if handleStoreErr(c, err) {
		return
	}
	c.w.Int(n)
}

func cmdZRem(c *Conn, args []string) {
	n, err := c.db().ZRem(args[1], args[2:])
	if handleStoreErr(c, err) {
		return
	}
	c.w.Int(n)
}

func cmdZRange(c *Conn, args []string)    { zrangeGeneric(c, args, false) }
func cmdZRevRange(c *Conn, args []string) { zrangeGeneric(c, args, true) }

func zrangeGeneric(c *Conn, args []string, rev bool) {
	start, err1 := strconv.Atoi(args[2])
	stop, err2 := strconv.Atoi(args[3])
	if err1 != nil || err2 != nil {
		c.w.Error("ERR value is not an integer or out of range")
		return
	}
	withScores := false
	for _, a := range args[4:] {
		if eqFold(a, "WITHSCORES") {
			withScores = true
		}
	}
	out, err := c.db().ZRange(args[1], start, stop, rev)
	if handleStoreErr(c, err) {
		return
	}
	writeZMembers(c, out, withScores)
}

func cmdZRangeByScore(c *Conn, args []string) {
	min, minExcl, err1 := parseRangeBound(args[2])
	max, maxExcl, err2 := parseRangeBound(args[3])
	if err1 != nil || err2 != nil {
		c.w.Error("ERR min or max is not a float")
		return
	}
	withScores := false
	for _, a := range args[4:] {
		if eqFold(a, "WITHSCORES") {
			withScores = true
		}
	}
	out, err := c.db().ZRangeByScore(args[1], min, max, minExcl, maxExcl, false)
	if handleStoreErr(c, err) {
		return
	}
	writeZMembers(c, out, withScores)
}

func cmdZRank(c *Conn, args []string)    { zrankGeneric(c, args, false) }
func cmdZRevRank(c *Conn, args []string) { zrankGeneric(c, args, true) }

func zrankGeneric(c *Conn, args []string, rev bool) {
	rank, ok, err := c.db().ZRank(args[1], args[2], rev)
	if handleStoreErr(c, err) {
		return
	}
	if !ok {
		c.w.NullBulk()
		return
	}
	c.w.Int(rank)
}

func cmdZCount(c *Conn, args []string) {
	min, _, err1 := parseRangeBound(args[2])
	max, _, err2 := parseRangeBound(args[3])
	if err1 != nil || err2 != nil {
		c.w.Error("ERR min or max is not a float")
		return
	}
	n, err := c.db().ZCount(args[1], min, max)
	if handleStoreErr(c, err) {
		return
	}
	c.w.Int(n)
}

func writeZMembers(c *Conn, members []store.ZMember, withScores bool) {
	if withScores {
		if c.w.Proto() >= 3 {
			// RESP3: array of [member, score] pairs.
			c.w.ArrayHeader(len(members))
			for _, m := range members {
				c.w.ArrayHeader(2)
				c.w.Bulk(m.Member)
				c.w.Double(formatScore(m.Score))
			}
			return
		}
		c.w.ArrayHeader(len(members) * 2)
		for _, m := range members {
			c.w.Bulk(m.Member)
			c.w.Bulk(formatScore(m.Score))
		}
		return
	}
	c.w.ArrayHeader(len(members))
	for _, m := range members {
		c.w.Bulk(m.Member)
	}
}

func parseScore(s string) (float64, error) {
	switch strings.ToLower(s) {
	case "+inf", "inf", "infinity":
		return math.Inf(1), nil
	case "-inf", "-infinity":
		return math.Inf(-1), nil
	}
	return strconv.ParseFloat(s, 64)
}

func parseRangeBound(s string) (val float64, exclusive bool, err error) {
	if strings.HasPrefix(s, "(") {
		v, e := parseScore(s[1:])
		return v, true, e
	}
	v, e := parseScore(s)
	return v, false, e
}

func formatScore(f float64) string {
	if math.IsInf(f, 1) {
		return "inf"
	}
	if math.IsInf(f, -1) {
		return "-inf"
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}
