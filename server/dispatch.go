package server

import (
	"fmt"
	"strings"
)

// handler is a command implementation. It receives the connection and the full
// argument vector (args[0] is the command name).
type handler struct {
	fn     func(c *Conn, args []string)
	arity  int  // minimum arg count including command name; negative = at least |arity|
	noMulti bool // if true, not queued inside MULTI (executes immediately)
}

var commands map[string]handler

func init() {
	commands = map[string]handler{
		// connection
		"PING":    {fn: cmdPing, arity: 1},
		"ECHO":    {fn: cmdEcho, arity: 2},
		"SELECT":  {fn: cmdSelect, arity: 2},
		"HELLO":   {fn: cmdHello, arity: -1, noMulti: true},
		"AUTH":    {fn: cmdAuth, arity: -2},
		"QUIT":    {fn: cmdQuit, arity: 1},
		"CLIENT":  {fn: cmdClient, arity: -2},
		"COMMAND": {fn: cmdCommand, arity: -1},
		"RESET":   {fn: cmdReset, arity: 1, noMulti: true},

		// server
		"INFO":     {fn: cmdInfo, arity: -1},
		"DBSIZE":   {fn: cmdDBSize, arity: 1},
		"FLUSHDB":  {fn: cmdFlushDB, arity: -1},
		"FLUSHALL": {fn: cmdFlushAll, arity: -1},
		"CONFIG":   {fn: cmdConfig, arity: -2},
		"TIME":     {fn: cmdTime, arity: 1},

		// generic key
		"DEL":       {fn: cmdDel, arity: -2},
		"UNLINK":    {fn: cmdDel, arity: -2},
		"EXISTS":    {fn: cmdExists, arity: -2},
		"TYPE":      {fn: cmdType, arity: 2},
		"KEYS":      {fn: cmdKeys, arity: 2},
		"EXPIRE":    {fn: cmdExpire, arity: -3},
		"PEXPIRE":   {fn: cmdPExpire, arity: -3},
		"EXPIREAT":  {fn: cmdExpireAt, arity: -3},
		"PEXPIREAT": {fn: cmdPExpireAt, arity: -3},
		"TTL":       {fn: cmdTTL, arity: 2},
		"PTTL":      {fn: cmdPTTL, arity: 2},
		"PERSIST":   {fn: cmdPersist, arity: 2},
		"RENAME":    {fn: cmdRename, arity: 3},
		"RENAMENX":  {fn: cmdRenameNX, arity: 3},
		"RANDOMKEY": {fn: cmdRandomKey, arity: 1},
		"SCAN":      {fn: cmdScan, arity: -2},

		// string
		"SET":         {fn: cmdSet, arity: -3},
		"GET":         {fn: cmdGet, arity: 2},
		"GETSET":      {fn: cmdGetSet, arity: 3},
		"GETDEL":      {fn: cmdGetDel, arity: 2},
		"SETNX":       {fn: cmdSetNX, arity: 3},
		"SETEX":       {fn: cmdSetEX, arity: 4},
		"PSETEX":      {fn: cmdPSetEX, arity: 4},
		"MSET":        {fn: cmdMSet, arity: -3},
		"MGET":        {fn: cmdMGet, arity: -2},
		"MSETNX":      {fn: cmdMSetNX, arity: -3},
		"APPEND":      {fn: cmdAppend, arity: 3},
		"STRLEN":      {fn: cmdStrLen, arity: 2},
		"INCR":        {fn: cmdIncr, arity: 2},
		"DECR":        {fn: cmdDecr, arity: 2},
		"INCRBY":      {fn: cmdIncrBy, arity: 3},
		"DECRBY":      {fn: cmdDecrBy, arity: 3},
		"INCRBYFLOAT": {fn: cmdIncrByFloat, arity: 3},
		"GETRANGE":    {fn: cmdGetRange, arity: 4},
		"SETRANGE":    {fn: cmdSetRange, arity: 4},

		// list
		"LPUSH":   {fn: cmdLPush, arity: -3},
		"RPUSH":   {fn: cmdRPush, arity: -3},
		"LPUSHX":  {fn: cmdLPushX, arity: -3},
		"RPUSHX":  {fn: cmdRPushX, arity: -3},
		"LPOP":    {fn: cmdLPop, arity: -2},
		"RPOP":    {fn: cmdRPop, arity: -2},
		"LLEN":    {fn: cmdLLen, arity: 2},
		"LINDEX":  {fn: cmdLIndex, arity: 3},
		"LSET":    {fn: cmdLSet, arity: 4},
		"LRANGE":  {fn: cmdLRange, arity: 4},
		"LTRIM":   {fn: cmdLTrim, arity: 4},
		"LREM":    {fn: cmdLRem, arity: 4},

		// set
		"SADD":      {fn: cmdSAdd, arity: -3},
		"SREM":      {fn: cmdSRem, arity: -3},
		"SISMEMBER": {fn: cmdSIsMember, arity: 3},
		"SCARD":     {fn: cmdSCard, arity: 2},
		"SMEMBERS":  {fn: cmdSMembers, arity: 2},
		"SPOP":      {fn: cmdSPop, arity: -2},
		"SRANDMEMBER": {fn: cmdSRandMember, arity: -2},
		"SUNION":    {fn: cmdSUnion, arity: -2},
		"SINTER":    {fn: cmdSInter, arity: -2},
		"SDIFF":     {fn: cmdSDiff, arity: -2},

		// hash
		"HSET":    {fn: cmdHSet, arity: -4},
		"HSETNX":  {fn: cmdHSetNX, arity: 4},
		"HGET":    {fn: cmdHGet, arity: 3},
		"HMGET":   {fn: cmdHMGet, arity: -3},
		"HMSET":   {fn: cmdHSet, arity: -4},
		"HDEL":    {fn: cmdHDel, arity: -3},
		"HLEN":    {fn: cmdHLen, arity: 2},
		"HEXISTS": {fn: cmdHExists, arity: 3},
		"HGETALL": {fn: cmdHGetAll, arity: 2},
		"HKEYS":   {fn: cmdHKeys, arity: 2},
		"HVALS":   {fn: cmdHVals, arity: 2},

		// sorted set
		"ZADD":          {fn: cmdZAdd, arity: -4},
		"ZSCORE":        {fn: cmdZScore, arity: 3},
		"ZINCRBY":       {fn: cmdZIncrBy, arity: 4},
		"ZCARD":         {fn: cmdZCard, arity: 2},
		"ZREM":          {fn: cmdZRem, arity: -3},
		"ZRANGE":        {fn: cmdZRange, arity: -4},
		"ZREVRANGE":     {fn: cmdZRevRange, arity: -4},
		"ZRANGEBYSCORE": {fn: cmdZRangeByScore, arity: -4},
		"ZRANK":         {fn: cmdZRank, arity: 3},
		"ZREVRANK":      {fn: cmdZRevRank, arity: 3},
		"ZCOUNT":        {fn: cmdZCount, arity: 4},

		// pubsub
		"SUBSCRIBE":    {fn: cmdSubscribe, arity: -2, noMulti: true},
		"UNSUBSCRIBE":  {fn: cmdUnsubscribe, arity: -1, noMulti: true},
		"PSUBSCRIBE":   {fn: cmdPSubscribe, arity: -2, noMulti: true},
		"PUNSUBSCRIBE": {fn: cmdPUnsubscribe, arity: -1, noMulti: true},
		"PUBLISH":      {fn: cmdPublish, arity: 3},

		// transactions
		"MULTI":   {fn: cmdMulti, arity: 1, noMulti: true},
		"EXEC":    {fn: cmdExec, arity: 1, noMulti: true},
		"DISCARD": {fn: cmdDiscard, arity: 1, noMulti: true},
		"WATCH":   {fn: cmdWatch, arity: -2, noMulti: true},
		"UNWATCH": {fn: cmdUnwatch, arity: 1, noMulti: true},
	}
}

func arityOK(h handler, n int) bool {
	if h.arity >= 0 {
		return n == h.arity
	}
	return n >= -h.arity
}

// dispatch routes a single command, honoring MULTI queueing and subscribe-mode
// restrictions.
func (c *Conn) dispatch(args []string) {
	name := normalizeCommand(args[0])
	h, ok := commands[name]
	if !ok {
		c.errf("ERR unknown command '%s', with args beginning with: %s",
			args[0], firstArg(args))
		return
	}
	if !arityOK(h, len(args)) {
		c.errf("ERR wrong number of arguments for '%s' command", strings.ToLower(name))
		return
	}

	// Subscribe-mode command restriction (RESP2). RESP3 lifts this, but we keep
	// it simple and allow the standard pub/sub control commands plus PING/RESET.
	if c.inSubscribeMode() && c.w.Proto() < 3 {
		switch name {
		case "SUBSCRIBE", "UNSUBSCRIBE", "PSUBSCRIBE", "PUNSUBSCRIBE", "PING", "QUIT", "RESET":
		default:
			c.errf("ERR Can't execute '%s': only (P|S)SUBSCRIBE / (P|S)UNSUBSCRIBE / PING / QUIT / RESET are allowed in this context", strings.ToLower(name))
			return
		}
	}

	// Transaction queueing.
	if c.inMulti && !h.noMulti {
		c.queued = append(c.queued, args)
		c.w.Simple("QUEUED")
		return
	}

	h.fn(c, args)
}

func firstArg(args []string) string {
	if len(args) > 1 {
		return "'" + args[1] + "'"
	}
	return ""
}

// --- reply helpers ---

func (c *Conn) errf(format string, a ...interface{}) {
	c.w.Error(fmt.Sprintf(format, a...))
}

func (c *Conn) wrongType() { c.w.Error("WRONGTYPE Operation against a key holding the wrong kind of value") }

// --- transactions ---

func cmdMulti(c *Conn, args []string) {
	if c.inMulti {
		c.w.Error("ERR MULTI calls can not be nested")
		return
	}
	c.inMulti = true
	c.multiErr = false
	c.queued = nil
	c.w.Simple("OK")
}

func cmdDiscard(c *Conn, args []string) {
	if !c.inMulti {
		c.w.Error("ERR DISCARD without MULTI")
		return
	}
	c.inMulti = false
	c.queued = nil
	c.multiErr = false
	c.watching = make(map[string]struct{})
	c.w.Simple("OK")
}

func cmdExec(c *Conn, args []string) {
	if !c.inMulti {
		c.w.Error("ERR EXEC without MULTI")
		return
	}
	queued := c.queued
	c.inMulti = false
	c.queued = nil
	c.watching = make(map[string]struct{})
	if c.multiErr {
		c.multiErr = false
		c.w.Error("EXECABORT Transaction discarded because of previous errors.")
		return
	}
	c.w.ArrayHeader(len(queued))
	for _, qargs := range queued {
		name := normalizeCommand(qargs[0])
		if h, ok := commands[name]; ok {
			h.fn(c, qargs)
		} else {
			c.w.Error("ERR unknown command")
		}
	}
}

func cmdWatch(c *Conn, args []string) {
	if c.inMulti {
		c.w.Error("ERR WATCH inside MULTI is not allowed")
		return
	}
	for _, k := range args[1:] {
		c.watching[k] = struct{}{}
	}
	c.w.Simple("OK")
}

func cmdUnwatch(c *Conn, args []string) {
	c.watching = make(map[string]struct{})
	c.w.Simple("OK")
}
