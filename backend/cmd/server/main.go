package main

import (
	"context"
	"os"
	"os/signal"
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

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	workerDone := make(chan struct{})
	go func() { defer close(workerDone); runEdgeRelay(ctx, server.EdgeRelay) }()
	server.ApiService.Start(ctx)
	cancel()
	<-workerDone
}
