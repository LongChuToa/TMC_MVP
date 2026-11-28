package main

import (
	edgehandler "TMC_MVP/internal/delivery/api/handler/edgesync"
	qrhandler "TMC_MVP/internal/delivery/api/handler/qr"
	"TMC_MVP/internal/delivery/api/middleware"
	userpostgres "TMC_MVP/internal/infra/postgres/usermanagement"
	"TMC_MVP/internal/infra/security"
	"TMC_MVP/internal/usecase/usermanagement/edgesync"
	"TMC_MVP/internal/usecase/usermanagement/qr"
	"context"
	"github.com/rs/zerolog/log"
	"time"
)

func configureQRManagement(server *Server) (*edgesync.Service, error) {
	transactions, err := userpostgres.NewUnitOfWork(server.Postgres)
	if err != nil {
		return nil, err
	}
	ids, clock := security.Identifiers{}, security.Clock{}
	service := qr.New(qr.Dependencies{Transactions: transactions, Responses: security.NewPersonalData(server.Config.PIIEncryptionKey, server.Config.PIIIndexKey), IDs: ids, Secrets: security.Secrets{}, Clock: clock})
	edge := edgesync.New(transactions, ids, clock)
	server.ApiService.RegisterQRManagement(qrhandler.New(service), edgehandler.New(edge), middleware.Bearer(security.NewTokens(server.Config.JWTSecret), clock))
	return edge, nil
}
func runEdgeRelay(ctx context.Context, service *edgesync.Service) {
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
