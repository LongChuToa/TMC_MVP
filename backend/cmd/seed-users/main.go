package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"TMC_MVP/internal/config"
	"TMC_MVP/internal/infra/clock"
	"TMC_MVP/internal/infra/identifier"
	"TMC_MVP/internal/infra/postgres"
	userpostgres "TMC_MVP/internal/infra/postgres/usermanagement"
	"TMC_MVP/internal/infra/security/password"
	"TMC_MVP/internal/infra/security/personaldata"
	"TMC_MVP/internal/usecase/usermanagement/policy"
	"TMC_MVP/internal/usecase/usermanagement/seeding"

	"github.com/joho/godotenv"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	// Environment variables take precedence; a local .env is optional.
	_ = godotenv.Load()
	seedPassword := os.Getenv("SEED_PASSWORD")
	if !policy.Text(seedPassword, 1024, true) || len([]rune(seedPassword)) < 12 {
		return fmt.Errorf("SEED_PASSWORD must contain 12 to 1024 characters")
	}
	cfg := config.LoadConfig()
	protector := personaldata.New(cfg.PIIEncryptionKey, cfg.PIIIndexKey)
	// Check key configuration before connecting or attempting a write.
	if _, _, err := protector.Encrypt("seed-configuration-check"); err != nil {
		return err
	}
	db, err := postgres.Connect(cfg)
	if err != nil {
		return err
	}
	pool, err := db.DB()
	if err != nil {
		return err
	}
	defer pool.Close()
	transactions, err := userpostgres.NewUnitOfWork(db)
	if err != nil {
		return err
	}
	service := seeding.New(seeding.Dependencies{
		Transactions: transactions,
		Passwords: password.Argon2id{},
		NationalIDs: protector,
		IDs: identifier.UUID{},
		Clock: clock.System{},
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	results, err := service.Run(ctx, fixtureUsers(), seedPassword)
	if err != nil {
		return err
	}
	fmt.Printf("Seeded %d User Management accounts.\n", len(results))
	return nil
}
