package main

import (
	"context"
	"time"

	"github.com/rs/zerolog/log"

	"TMC_MVP/internal/usecase"
)

func runEdgeRelay(ctx context.Context, service *usecase.EdgeService) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		jobCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		err := service.Publish(jobCtx)
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Warn().Err(err).Msg("Edge outbox relay failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
