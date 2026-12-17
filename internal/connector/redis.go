package connector

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisSender publishes delivery payloads to a Redis Stream (PRD §5.14).
// target_config: {"addr":"127.0.0.1:6379","stream":"name","maxlen":10000,
// "username":"","password":"","db":0}. Only addr and stream are required.
type redisSender struct{}

func init() { Register("redis", redisSender{}) }

var redisClients sync.Map // key -> *redis.Client

func redisClientFor(target map[string]any) (*redis.Client, string, error) {
	addr, _ := target["addr"].(string)
	stream, _ := target["stream"].(string)
	if addr == "" || stream == "" {
		return nil, "", fmt.Errorf("redis destination needs addr and stream")
	}
	key := addr
	if u, _ := target["username"].(string); u != "" {
		key += "\x00" + u
	}
	var db int
	switch t := target["db"].(type) {
	case float64:
		db = int(t)
	case int:
		db = t
	}
	key += fmt.Sprintf("\x00%d", db)
	if c, ok := redisClients.Load(key); ok {
		return c.(*redis.Client), stream, nil
	}
	opt := &redis.Options{Addr: addr, DB: db, DialTimeout: 5 * time.Second}
	if u, _ := target["username"].(string); u != "" {
		opt.Username = u
	}
	if p, _ := target["password"].(string); p != "" {
		opt.Password = p
	}
	c := redis.NewClient(opt)
	actual, loaded := redisClients.LoadOrStore(key, c)
	if loaded {
		_ = c.Close()
		return actual.(*redis.Client), stream, nil
	}
	return c, stream, nil
}

func (redisSender) Send(ctx context.Context, cfg Config, body []byte) Result {
	var maxlen int64
	switch t := cfg.Target["maxlen"].(type) {
	case float64:
		maxlen = int64(t)
	case int:
		maxlen = int64(t)
	}
	c, stream, err := redisClientFor(cfg.Target)
	if err != nil {
		return Result{ErrMsg: err.Error()}
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	args := &redis.XAddArgs{
		Stream: stream,
		Values: map[string]any{
			"event_id":    cfg.EventID,
			"delivery_id": cfg.DeliveryID,
			"event_type":  cfg.EventType,
			"payload":     string(body),
		},
	}
	if maxlen > 0 {
		args.MaxLen = maxlen
		args.Approx = true
	}
	if err := c.XAdd(ctx, args).Err(); err != nil {
		return Result{Retry: true, ErrMsg: "redis: " + err.Error()}
	}
	return Result{OK: true}
}
