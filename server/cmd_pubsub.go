package server

func cmdSubscribe(c *Conn, args []string) {
	for _, ch := range args[1:] {
		c.engine.PubSub().Subscribe(ch, c)
		c.subscribed[ch] = struct{}{}
		c.w.PushHeader(3)
		c.w.Bulk("subscribe")
		c.w.Bulk(ch)
		c.w.Int(int64(len(c.subscribed) + len(c.psubscribed)))
	}
}

func cmdUnsubscribe(c *Conn, args []string) {
	chans := args[1:]
	if len(chans) == 0 {
		// Unsubscribe from all.
		for ch := range c.subscribed {
			chans = append(chans, ch)
		}
		if len(chans) == 0 {
			c.w.PushHeader(3)
			c.w.Bulk("unsubscribe")
			c.w.NullBulk()
			c.w.Int(int64(len(c.subscribed) + len(c.psubscribed)))
			return
		}
	}
	for _, ch := range chans {
		c.engine.PubSub().Unsubscribe(ch, c)
		delete(c.subscribed, ch)
		c.w.PushHeader(3)
		c.w.Bulk("unsubscribe")
		c.w.Bulk(ch)
		c.w.Int(int64(len(c.subscribed) + len(c.psubscribed)))
	}
}

func cmdPSubscribe(c *Conn, args []string) {
	for _, pat := range args[1:] {
		c.engine.PubSub().PSubscribe(pat, c)
		c.psubscribed[pat] = struct{}{}
		c.w.PushHeader(3)
		c.w.Bulk("psubscribe")
		c.w.Bulk(pat)
		c.w.Int(int64(len(c.subscribed) + len(c.psubscribed)))
	}
}

func cmdPUnsubscribe(c *Conn, args []string) {
	pats := args[1:]
	if len(pats) == 0 {
		for pat := range c.psubscribed {
			pats = append(pats, pat)
		}
		if len(pats) == 0 {
			c.w.PushHeader(3)
			c.w.Bulk("punsubscribe")
			c.w.NullBulk()
			c.w.Int(int64(len(c.subscribed) + len(c.psubscribed)))
			return
		}
	}
	for _, pat := range pats {
		c.engine.PubSub().PUnsubscribe(pat, c)
		delete(c.psubscribed, pat)
		c.w.PushHeader(3)
		c.w.Bulk("punsubscribe")
		c.w.Bulk(pat)
		c.w.Int(int64(len(c.subscribed) + len(c.psubscribed)))
	}
}

func cmdPublish(c *Conn, args []string) {
	n := c.engine.PubSub().Publish(args[1], args[2])
	c.w.Int(int64(n))
}
