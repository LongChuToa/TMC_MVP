package api

import "github.com/rs/zerolog/log"

func (s *Service) Start() {
	log.Info().Str("port", s.port).Msg("Service started")

	if err := s.engine.Run(":" + s.port); err != nil {
		log.Fatal().Err(err).Msg("Failed to start Service")
		return
	}
}
