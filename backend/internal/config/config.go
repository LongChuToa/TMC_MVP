package config

import (
	"os"
	"strings"

	"github.com/joho/godotenv"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

type Config struct {
	AppPort          string
	DatabaseURL      string
	DBHost           string
	DBPort           string
	DBUser           string
	DBPassword       string
	DBName           string
	JWTSecret        string
	PIIEncryptionKey string
	PIIIndexKey      string
	AllowedOrigins   []string
	TLSCertFile      string
	TLSKeyFile       string
	TLSClientCAFile  string
	QRGateClients    string
}

func LoadConfig() *Config {

	return &Config{
		AppPort:          getEnv("APP_PORT", "5000"),
		DatabaseURL:      strings.TrimSpace(getEnv("DATABASE_URL", "")),
		DBHost:           getEnv("DB_HOST", "localhost"),
		DBPort:           getEnv("DB_PORT", "5432"),
		DBUser:           getEnv("DB_USER", "tmc-dev"),
		DBPassword:       getEnv("DB_PASSWORD", "tmc-dev-password"),
		DBName:           getEnv("DB_NAME", "tmc"),
		JWTSecret:        getEnv("JWT_SECRET_KEY", "secret-key-at-local-development"),
		PIIEncryptionKey: getEnv("PII_ENCRYPTION_KEY", ""),
		PIIIndexKey:      getEnv("PII_INDEX_KEY", ""),
		AllowedOrigins:   splitCSV(getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173,http://localhost:5174,http://127.0.0.1:5174")),
		TLSCertFile:      getEnv("TLS_CERT_FILE", ""),
		TLSKeyFile:       getEnv("TLS_KEY_FILE", ""),
		TLSClientCAFile:  getEnv("TLS_CLIENT_CA_FILE", ""),
		QRGateClients:    getEnv("QR_GATE_CLIENTS", "[]"),
	}
}

func getEnv(key, fallback string) string {
	value, exists := os.LookupEnv(key)
	if exists && value != "" {
		return value
	}

	return fallback
}

func splitCSV(value string) []string {
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if origin := strings.TrimSpace(part); origin != "" {
			result = append(result, origin)
		}
	}
	return result
}

func InitDotenv() error {
	err := godotenv.Load()
	if err != nil {
		log.Warn().Msg(".env file not found, using system environment variables")
		return err
	}

	return err
}

func InitZerolog() {
	zerolog.TimeFieldFormat = zerolog.TimeFormatUnix
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})
}
