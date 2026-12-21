// Package redis wraps go-redis for every service and keeps named Lua scripts.
package redis

import (
	"context"
	"fmt"

	goredis "github.com/redis/go-redis/v9"
)

type Client struct {
	*goredis.Client
	scripts map[string]*goredis.Script
}

// Open connects to addr and pings, so a bad address or a down Redis fails at startup. The caller closes the client on shutdown.
func Open(ctx context.Context, addr string) (*Client, error) {
	c := goredis.NewClient(&goredis.Options{Addr: addr})
	if err := c.Ping(ctx).Err(); err != nil {
		c.Close()
		return nil, err
	}
	return &Client{Client: c, scripts: map[string]*goredis.Script{}}, nil
}

// Register names a Lua script. Call it at startup, before any Run: it is not safe to call while Run is in use.
func (c *Client) Register(name, src string) {
	c.scripts[name] = goredis.NewScript(src)
}

// Run runs a registered script. It sends only the script's hash, and sends the source once if Redis has not seen it yet.
func (c *Client) Run(ctx context.Context, name string, keys []string, args ...any) (any, error) {
	s, ok := c.scripts[name]
	if !ok {
		return nil, fmt.Errorf("redis: script %q not registered", name)
	}
	return s.Run(ctx, c.Client, keys, args...).Result()
}
