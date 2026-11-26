package main

import (
	"fmt"
	"log"
	"net/http"

	"TMC_MVP/internal/config"
	httpdelivery "TMC_MVP/internal/delivery/http"
	"TMC_MVP/internal/infra/postgres"

	"gorm.io/gorm"
)

func ProvideDatabase(cfg *config.Config) (*gorm.DB, func(), error) {
	db, err := postgres.Connect(cfg)
	if err != nil {
		return nil, nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, nil, fmt.Errorf("get database pool: %w", err)
	}
	cleanup := func() {
		if err := sqlDB.Close(); err != nil {
			log.Printf("close database pool: %v", err)
		}
	}
	return db, cleanup, nil
}

func ProvideHTTPServer(cfg *config.Config, db *gorm.DB) (*http.Server, error) {
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get health-check database pool: %w", err)
	}
	return httpdelivery.NewServer(cfg, sqlDB), nil
}
