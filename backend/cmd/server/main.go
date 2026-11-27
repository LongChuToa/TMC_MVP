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

	server.ApiService.Start()
}
