package server

import (
	"runtime"
	"strconv"
	"strings"
	"time"
)

func cmdPing(c *Conn, args []string) {
	if len(args) == 2 {
		c.w.Bulk(args[1])
		return
	}
	c.w.Simple("PONG")
}

func cmdEcho(c *Conn, args []string) { c.w.Bulk(args[1]) }

func cmdQuit(c *Conn, args []string) {
	c.w.Simple("OK")
	c.w.Flush()
	c.netc.Close()
}

func cmdSelect(c *Conn, args []string) {
	idx, err := strconv.Atoi(args[1])
	if err != nil || idx < 0 || idx >= numDBs {
		c.w.Error("ERR DB index is out of range")
		return
	}
	c.dbIdx = idx
	c.w.Simple("OK")
}

func cmdAuth(c *Conn, args []string) {
	// No password configured: Redis returns this specific error.
	c.w.Error("ERR Client sent AUTH, but no password is set. Did you mean AUTH <username> <password>?")
}

// cmdHello negotiates the protocol version. Standard clients send HELLO on
// connect; go-redis and redis-py use it to enable RESP3.
func cmdHello(c *Conn, args []string) {
	if len(args) >= 2 {
		ver, err := strconv.Atoi(args[1])
		if err != nil || (ver != 2 && ver != 3) {
			c.w.Error("NOPROTO unsupported protocol version")
			return
		}
		c.w.SetProto(ver)
		// Parse optional AUTH <user> <pass> and SETNAME <name>.
		for i := 2; i < len(args); i++ {
			switch {
			case eqFold(args[i], "AUTH") && i+2 < len(args):
				i += 2 // accept any credentials (no auth configured)
			case eqFold(args[i], "SETNAME") && i+1 < len(args):
				c.name = args[i+1]
				i++
			}
		}
	}
	// Reply is a map of server fields.
	c.w.MapHeader(7)
	c.w.Bulk("server")
	c.w.Bulk("zenith")
	c.w.Bulk("version")
	c.w.Bulk("7.4.0")
	c.w.Bulk("proto")
	c.w.Int(int64(c.w.Proto()))
	c.w.Bulk("id")
	c.w.Int(int64(c.connID))
	c.w.Bulk("mode")
	c.w.Bulk("standalone")
	c.w.Bulk("role")
	c.w.Bulk("master")
	c.w.Bulk("modules")
	c.w.ArrayHeader(0)
}

func cmdReset(c *Conn, args []string) {
	c.engine.PubSub().RemoveAll(c)
	c.subscribed = make(map[string]struct{})
	c.psubscribed = make(map[string]struct{})
	c.inMulti = false
	c.queued = nil
	c.multiErr = false
	c.watching = make(map[string]struct{})
	c.dbIdx = 0
	c.w.Simple("RESET")
}

func cmdClient(c *Conn, args []string) {
	sub := strings.ToUpper(args[1])
	switch sub {
	case "SETNAME":
		if len(args) >= 3 {
			c.name = args[2]
		}
		c.w.Simple("OK")
	case "GETNAME":
		c.w.Bulk(c.name)
	case "ID":
		c.w.Int(int64(c.connID))
	case "SETINFO":
		c.w.Simple("OK")
	case "NO-EVICT", "NO-TOUCH":
		c.w.Simple("OK")
	case "INFO":
		c.w.Bulk("id=" + strconv.FormatUint(c.connID, 10) + " name=" + c.name)
	default:
		c.w.Simple("OK")
	}
}

func cmdCommand(c *Conn, args []string) {
	if len(args) >= 2 {
		switch strings.ToUpper(args[1]) {
		case "COUNT":
			c.w.Int(int64(len(commands)))
			return
		case "DOCS":
			c.w.MapHeader(0)
			return
		}
	}
	// Bare COMMAND: return an empty-ish array; clients tolerate this.
	c.w.ArrayHeader(0)
}

func cmdConfig(c *Conn, args []string) {
	sub := strings.ToUpper(args[1])
	switch sub {
	case "GET":
		// Return requested parameters as a map. Clients commonly query
		// "save", "maxmemory", "appendonly".
		pairs := configGet(args[2:])
		c.w.MapHeader(len(pairs) / 2)
		for i := 0; i < len(pairs); i += 2 {
			c.w.Bulk(pairs[i])
			c.w.Bulk(pairs[i+1])
		}
	case "SET":
		c.w.Simple("OK")
	case "RESETSTAT", "REWRITE":
		c.w.Simple("OK")
	default:
		c.w.Error("ERR Unknown CONFIG subcommand")
	}
}

func configGet(params []string) []string {
	defaults := map[string]string{
		"maxmemory":        "0",
		"maxmemory-policy": "noeviction",
		"save":             "3600 1 300 100 60 10000",
		"appendonly":       "no",
		"timeout":          "0",
		"databases":        strconv.Itoa(numDBs),
	}
	var out []string
	for _, p := range params {
		// Support glob-ish "*" by returning all.
		if p == "*" {
			for k, v := range defaults {
				out = append(out, k, v)
			}
			continue
		}
		if v, ok := defaults[strings.ToLower(p)]; ok {
			out = append(out, strings.ToLower(p), v)
		}
	}
	return out
}

func cmdInfo(c *Conn, args []string) {
	var b strings.Builder
	b.WriteString("# Server\r\n")
	b.WriteString("redis_version:7.4.0\r\n")
	b.WriteString("redis_mode:standalone\r\n")
	b.WriteString("os:" + runtime.GOOS + "\r\n")
	b.WriteString("arch_bits:64\r\n")
	b.WriteString("go_version:" + runtime.Version() + "\r\n")
	b.WriteString("# Clients\r\nconnected_clients:1\r\n")
	b.WriteString("# Keyspace\r\n")
	for i := 0; i < numDBs; i++ {
		n := c.engine.DB(i).Size()
		if n > 0 {
			b.WriteString("db" + strconv.Itoa(i) + ":keys=" + strconv.Itoa(n) + ",expires=0,avg_ttl=0\r\n")
		}
	}
	c.w.Bulk(b.String())
}

func cmdDBSize(c *Conn, args []string) {
	c.w.Int(int64(c.db().Size()))
}

func cmdFlushDB(c *Conn, args []string) {
	c.db().FlushAll()
	c.w.Simple("OK")
}

func cmdFlushAll(c *Conn, args []string) {
	c.engine.FlushAll()
	c.w.Simple("OK")
}

func cmdTime(c *Conn, args []string) {
	now := time.Now()
	c.w.ArrayHeader(2)
	c.w.Bulk(strconv.FormatInt(now.Unix(), 10))
	c.w.Bulk(strconv.FormatInt(int64(now.Nanosecond()/1000), 10))
}
