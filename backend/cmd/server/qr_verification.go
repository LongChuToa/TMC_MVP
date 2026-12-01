package main

import (
	verificationhandler "TMC_MVP/internal/delivery/api/handler/qrverification"
	"TMC_MVP/internal/delivery/api/middleware"
	"TMC_MVP/internal/infra/clock"
	"TMC_MVP/internal/infra/identifier"
	verificationpostgres "TMC_MVP/internal/infra/postgres"
	"TMC_MVP/internal/infra/security"
	"TMC_MVP/internal/infra/security/qrsignature"
	"TMC_MVP/internal/usecase"
	"TMC_MVP/internal/usecase/verification"
	"context"
	"encoding/json"
	"fmt"
	"github.com/rs/zerolog/log"
	"strings"
	"time"
)

func configureQRVerification(server *Server) error {
	caller, err := middleware.QRCaller(server.Config.QRGateClients)
	if err != nil {
		return err
	}
	var clients []json.RawMessage
	if value := strings.TrimSpace(server.Config.QRGateClients); value != "" {
		if err := json.Unmarshal([]byte(value), &clients); err != nil {
			return err
		}
	}
	if len(clients) > 0 && server.Config.TLSCertFile == "" {
		return fmt.Errorf("QR_GATE_CLIENTS requires the TLS listener and verified client certificates")
	}
	store, err := verificationpostgres.NewQRVerificationStore(server.Postgres)
	if err != nil {
		return err
	}
	server.QRVerification = verification.New(verification.Dependencies{Store: store, Signatures: qrsignature.Ed25519{},
		EmergencyStore: store, TokenHasher: security.Opaque{}, IDs: identifier.UUID{}, Clock: clock.System{}})
	server.QRNonceMaintenance = store
	server.ApiService.RegisterQRVerification(verificationhandler.New(server.QRVerification), caller)
	return nil
}

func runQRNonceCleanup(ctx context.Context, maintenance usecase.QRNonceMaintenance) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		job, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := maintenance.Prune(job, time.Now().UTC())
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Warn().Err(err).Msg("QR nonce cleanup failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
