// Command worker runs the event pipeline: it claims durable outbox records,
// resolves matching routes into deliveries, publishes to the pf:events stream,
// and executes due HTTP deliveries with retry and dead-letter handling
// (PRD §5.10, TDD §2-§3, §6).
package main

import (
	"context"
	"log"
	"time"

	"github.com/stacklab-cs/payloadfox/internal/config"
	"github.com/stacklab-cs/payloadfox/internal/db"
	"github.com/stacklab-cs/payloadfox/internal/secrets"
	"github.com/stacklab-cs/payloadfox/internal/tunnel"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	if err := secrets.SetKey(cfg.EncryptionKey); err != nil {
		log.Fatalf("encryption key: %v", err)
	}
	ctx := context.Background()
	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer pool.Close()

	ca, err := tunnel.LoadOrCreate(cfg.TunnelCADir)
	if err != nil {
		log.Fatalf("tunnel ca: %v", err)
	}
	reg := tunnel.NewRegistry(pool)
	tunnel.Default = reg
	// The gateway certificate must be valid for the host agents actually dial
	// (TUNNEL_PUBLIC_ADDR), not only the dev SANs.
	gw, err := tunnel.NewGateway(pool, ca, reg, cfg.TunnelPublicAddr, cfg.TunnelAddr)
	if err != nil {
		log.Fatalf("tunnel gateway: %v", err)
	}
	go func() {
		if err := gw.Listen(ctx, cfg.TunnelAddr); err != nil {
			log.Printf("tunnel gateway stopped: %v", err)
		}
	}()
	go reg.HeartbeatLoop(ctx, pool, 90*time.Second)

	log.Println("worker started")
	go dispatchLoop(ctx, pool, cfg.RedisAddr)
	executeLoop(ctx, pool)
}
