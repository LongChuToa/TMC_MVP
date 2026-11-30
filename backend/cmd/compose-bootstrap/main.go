// compose-bootstrap prepares the self-contained local Compose stack.
// Business data is seeded by the existing seed-users command.
package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"TMC_MVP/internal/config"
	"TMC_MVP/internal/infra/postgres"

	"github.com/joho/godotenv"
)

type settings struct {
	AdminPassword string
	AppPassword   string
	JWTSecret     string
	PIIKey        string
	IndexKey      string
	SeedPassword  string
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: compose-bootstrap init|migrate|seed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if args[0] == "init" {
		return initialize("/run/tmc", "/run/tmc/source.env")
	}
	if args[0] != "migrate" && args[0] != "seed" {
		return errors.New("unknown bootstrap command")
	}
	db, err := postgres.Connect(config.LoadConfig())
	if err != nil {
		return err
	}
	pool, err := db.DB()
	if err != nil {
		return err
	}
	defer pool.Close()
	conn, err := pool.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	// Serialize bootstrap across commits and across the separate seed process.
	if _, err = conn.ExecContext(ctx, "SELECT pg_advisory_lock(18692026)"); err != nil {
		return err
	}
	defer conn.ExecContext(context.Background(), "SELECT pg_advisory_unlock(18692026)")
	if args[0] == "migrate" {
		return migrate(ctx, conn, "/migrations", "/run/tmc/database/settings.json")
	}
	return seed(ctx, conn)
}

func settingsFromFile(path string) (settings, error) {
	values, err := godotenv.Read(path)
	if err != nil {
		return settings{}, errors.New("backend/.env is required and must be readable")
	}
	s := settings{
		AdminPassword: values["POSTGRES_PASSWORD"], AppPassword: values["DB_PASSWORD"],
		JWTSecret: values["JWT_SECRET_KEY"], PIIKey: values["PII_ENCRYPTION_KEY"],
		IndexKey: values["PII_INDEX_KEY"], SeedPassword: values["SEED_PASSWORD"],
	}
	for name, value := range map[string]string{
		"POSTGRES_PASSWORD": s.AdminPassword, "DB_PASSWORD": s.AppPassword, "SEED_PASSWORD": s.SeedPassword,
	} {
		if utf8.RuneCountInString(value) < 12 || utf8.RuneCountInString(value) > 1024 || strings.TrimSpace(value) != value || strings.ContainsAny(value, "\x00\r\n") {
			return settings{}, fmt.Errorf("%s in backend/.env must contain 12 to 1024 characters without surrounding whitespace or line breaks", name)
		}
	}
	if s.AdminPassword == s.AppPassword {
		return settings{}, errors.New("POSTGRES_PASSWORD and DB_PASSWORD in backend/.env must differ")
	}
	if len(s.JWTSecret) < 32 || strings.ContainsAny(s.JWTSecret, "\x00\r\n") {
		return settings{}, errors.New("JWT_SECRET_KEY in backend/.env must contain at least 32 bytes without line breaks")
	}
	for name, value := range map[string]string{"PII_ENCRYPTION_KEY": s.PIIKey, "PII_INDEX_KEY": s.IndexKey} {
		decoded, err := base64.StdEncoding.DecodeString(value)
		if err != nil || len(decoded) != 32 || base64.StdEncoding.EncodeToString(decoded) != value {
			return settings{}, fmt.Errorf("%s in backend/.env must be canonical base64 for 32 bytes", name)
		}
	}
	if s.PIIKey == s.IndexKey {
		return settings{}, errors.New("PII_ENCRYPTION_KEY and PII_INDEX_KEY in backend/.env must differ")
	}
	for name, expected := range map[string]string{"DB_HOST": "postgres", "DB_PORT": "5432", "DB_NAME": "tmc", "DB_USER": "tmc_app", "DATABASE_URL": ""} {
		if value := values[name]; value != "" && value != expected {
			return settings{}, fmt.Errorf("%s in backend/.env does not match the managed Compose database settings", name)
		}
	}
	return s, nil
}

func initialize(root, source string) error {
	provided, err := settingsFromFile(source)
	if err != nil {
		return err
	}
	app, database, postgres := filepath.Join(root, "app"), filepath.Join(root, "database"), filepath.Join(root, "postgres")
	for _, dir := range []string{app, database, postgres} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
	}
	manifest := filepath.Join(database, "settings.json")
	var values settings
	data, err := os.ReadFile(manifest)
	if err == nil {
		if err := json.Unmarshal(data, &values); err != nil {
			return errors.New("bootstrap settings are unreadable; restore the configuration volumes")
		}
		if values != provided {
			return errors.New("backend/.env differs from the persisted credentials or encryption keys; restore the matching .env or perform an explicit credential rotation")
		}
		for path, expected := range values.files(root) {
			actual, err := os.ReadFile(path)
			if err != nil || string(actual) != expected {
				return errors.New("bootstrap configuration is missing or inconsistent; restore the configuration volumes")
			}
		}
		fmt.Println("Validated required backend/.env against the persisted configuration.")
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, dir := range []string{app, database, postgres} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		if len(entries) != 0 {
			return errors.New("partial bootstrap configuration found; restore configuration instead of replacing encryption keys")
		}
	}
	values = provided
	for path, content := range values.files(root) {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			return err
		}
	}
	data, err = json.Marshal(values)
	if err != nil {
		return err
	}
	if err := os.WriteFile(manifest, data, 0600); err != nil {
		return err
	}
	fmt.Println("Loaded required backend/.env into service configuration; values are not logged.")
	return nil
}

func (s settings) files(root string) map[string]string {
	return map[string]string{
		filepath.Join(root, "postgres", "password"):  s.AdminPassword + "\n",
		filepath.Join(root, "database", "admin.env"): "DB_HOST=postgres\nDB_PORT=5432\nDB_NAME=tmc\nDB_USER=postgres\nDB_PASSWORD=" + shellValue(s.AdminPassword) + "\nDATABASE_URL=\n",
		filepath.Join(root, "app", "runtime.env"):    "DB_HOST=postgres\nDB_PORT=5432\nDB_NAME=tmc\nDB_USER=tmc_app\nDB_PASSWORD=" + shellValue(s.AppPassword) + "\nDATABASE_URL=\nJWT_SECRET_KEY=" + shellValue(s.JWTSecret) + "\nPII_ENCRYPTION_KEY=" + shellValue(s.PIIKey) + "\nPII_INDEX_KEY=" + shellValue(s.IndexKey) + "\n",
		filepath.Join(root, "app", "seed-password"):  s.SeedPassword + "\n",
	}
}

// Preserve the original representation for safe values, and quote arbitrary
// supplied passwords before loading the derived files through POSIX sh.
func shellValue(value string) string {
	if value != "" && strings.IndexFunc(value, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_./+=:-", r))
	}) == -1 {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func migrate(ctx context.Context, conn *sql.Conn, dir, settingsFile string) error {
	_, err := conn.ExecContext(ctx, `CREATE SCHEMA IF NOT EXISTS tmc_bootstrap;
CREATE TABLE IF NOT EXISTS tmc_bootstrap.migrations (name text PRIMARY KEY, checksum text NOT NULL, applied_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE IF NOT EXISTS tmc_bootstrap.state (singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton), seeded_at timestamptz);
INSERT INTO tmc_bootstrap.state(singleton) VALUES (true) ON CONFLICT DO NOTHING;`)
	if err != nil {
		return err
	}
	paths, err := filepath.Glob(filepath.Join(dir, "V*.sql"))
	if err != nil || len(paths) == 0 {
		return errors.New("no migration files found")
	}
	sort.Strings(paths)
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name := filepath.Base(path)
		hash := sha256.Sum256(data)
		checksum := hex.EncodeToString(hash[:])
		var previous string
		err = conn.QueryRowContext(ctx, "SELECT checksum FROM tmc_bootstrap.migrations WHERE name=$1", name).Scan(&previous)
		if err == nil {
			if previous != checksum {
				return fmt.Errorf("migration %s changed after it was applied", name)
			}
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err := applyMigration(ctx, conn, name, checksum, string(data)); err != nil {
			return fmt.Errorf("migration %s failed: %w", name, err)
		}
		fmt.Println("Applied", name)
	}
	data, err := os.ReadFile(settingsFile)
	if err != nil {
		return err
	}
	var values settings
	if err := json.Unmarshal(data, &values); err != nil {
		return errors.New("persisted database configuration is unreadable")
	}
	password := values.AppPassword
	if utf8.RuneCountInString(password) < 12 {
		return errors.New("application database password is missing")
	}
	var exists bool
	if err = conn.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM pg_roles WHERE rolname='tmc_app')").Scan(&exists); err != nil {
		return err
	}
	if !exists {
		// PostgreSQL role DDL does not support bind parameters for passwords.
		literal := "'" + strings.ReplaceAll(password, "'", "''") + "'"
		if _, err = conn.ExecContext(ctx, "CREATE ROLE tmc_app LOGIN PASSWORD "+literal); err != nil {
			return err
		}
	}
	_, err = conn.ExecContext(ctx, `GRANT tmc_user_qr_app TO tmc_app;
GRANT USAGE ON SCHEMA tmc_bootstrap TO tmc_app;
GRANT SELECT, UPDATE ON tmc_bootstrap.state TO tmc_app;`)
	if err == nil {
		fmt.Println("Migrations are current; application database role is ready.")
	}
	return err
}

func applyMigration(ctx context.Context, conn *sql.Conn, name, checksum, script string) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, script); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO tmc_bootstrap.migrations(name,checksum) VALUES ($1,$2)", name, checksum); err != nil {
		return err
	}
	return tx.Commit()
}

func seed(ctx context.Context, conn *sql.Conn) error {
	var seeded sql.NullTime
	if err := conn.QueryRowContext(ctx, "SELECT seeded_at FROM tmc_bootstrap.state WHERE singleton").Scan(&seeded); err != nil {
		return err
	}
	if seeded.Valid {
		fmt.Println("Initial development accounts already exist; skipping seed.")
		return nil
	}
	password, err := os.ReadFile("/run/tmc/app/seed-password")
	if err != nil {
		return err
	}
	command := exec.CommandContext(ctx, "/app/seed-users")
	command.Env = append(os.Environ(), "SEED_PASSWORD="+strings.TrimSpace(string(password)))
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("initial development seed failed: %w", err)
	}
	_, err = conn.ExecContext(ctx, "UPDATE tmc_bootstrap.state SET seeded_at=now() WHERE singleton")
	return err
}
