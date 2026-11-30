package main

import (
	"TMC_MVP/internal/config"
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/rs/zerolog/log"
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

	if err := configureUserManagement(server); err != nil {
		log.Error().Err(err).Msg("Failed to configure User Management")
		return
	}

	if err := server.ApiService.ConfigureTLS(server.Config.TLSCertFile, server.Config.TLSKeyFile, server.Config.TLSClientCAFile); err != nil {
		log.Fatal().Err(err).Msg("Invalid TLS configuration")
		return
	}
	edge, err := configureQRManagement(server)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to configure QR Management")
		return
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	workerDone := make(chan struct{})
	go func() { defer close(workerDone); runEdgeRelay(ctx, edge) }()
	server.ApiService.Start(ctx)
	cancel()
	<-workerDone
}
