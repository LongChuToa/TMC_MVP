package main

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/rs/zerolog/log"

	"TMC_MVP/internal/config"
)

func main() {
	config.InitZerolog()
	_ = config.InitDotenv()

	server, err := InitializeServer()
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to initialize server")
		return
	}

	sqlDB, err := server.Postgres.DB()
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to get PostgreSQL connection pool")
		return
	}

	defer func() {
		if err := sqlDB.Close(); err != nil {
			log.Error().Err(err).Msg("Failed to close PostgreSQL connection pool")
		}
	}()

	if err := configureQRVerification(server); err != nil {
		log.Fatal().Err(err).Msg("Failed to configure QR verification")
		return
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	var workers sync.WaitGroup
	workers.Add(2)
	go func() { defer workers.Done(); runEdgeRelay(ctx, server.EdgeRelay) }()
	go func() { defer workers.Done(); runQRNonceCleanup(ctx, server.QRNonceMaintenance) }()
	server.ApiService.Start(ctx)
	cancel()
	workers.Wait()
}
