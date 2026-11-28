package main

import (
	"TMC_MVP/internal/config"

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

	server.ApiService.Start()
}
