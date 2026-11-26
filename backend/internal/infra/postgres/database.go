package postgres

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"TMC_MVP/internal/config"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const connectionTimeout = 5 * time.Second

func Connect(cfg *config.Config) (*gorm.DB, error) {
	connConfig, err := connectionConfig(cfg)
	if err != nil {
		return nil, err
	}

	sqlDB := stdlib.OpenDB(*connConfig)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	sqlDB.SetConnMaxIdleTime(5 * time.Minute)

	db, err := gorm.Open(gormpostgres.New(gormpostgres.Config{
		Conn: sqlDB,
	}), &gorm.Config{
		DisableAutomaticPing: true,
	})
	if err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("initialize GORM: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), connectionTimeout)
	defer cancel()

	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping PostgreSQL: %w", err)
	}

	return db, nil
}

func connectionConfig(cfg *config.Config) (*pgx.ConnConfig, error) {
	if cfg == nil {
		return nil, errors.New("database configuration is required")
	}

	dsn := strings.TrimSpace(cfg.DatabaseURL)
	if dsn == "" {
		connectionURL := url.URL{
			Scheme: "postgresql",
			User:   url.UserPassword(cfg.DBUser, cfg.DBPassword),
			Host:   net.JoinHostPort(cfg.DBHost, cfg.DBPort),
			Path:   "/" + cfg.DBName,
		}
		dsn = connectionURL.String()
	}

	connConfig, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, errors.New("invalid database configuration: check DATABASE_URL or DB_* values")
	}

	connConfig.RuntimeParams["search_path"] = "user_qr"
	if connConfig.ConnectTimeout == 0 || connConfig.ConnectTimeout > connectionTimeout {
		connConfig.ConnectTimeout = connectionTimeout
	}

	return connConfig, nil
}
