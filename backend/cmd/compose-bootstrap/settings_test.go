package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/joho/godotenv"
)

func testSettings(t *testing.T) (string, map[string]string) {
	t.Helper()
	values := map[string]string{
		"POSTGRES_PASSWORD": "admin-password-for-tests", "DB_PASSWORD": "application-password-for-tests",
		"JWT_SECRET_KEY": "a-32-byte-or-longer-jwt-test-secret", "SEED_PASSWORD": "development-password-for-tests",
		"PII_ENCRYPTION_KEY": base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 32)),
		"PII_INDEX_KEY":      base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{2}, 32)),
	}
	path := filepath.Join(t.TempDir(), ".env")
	if err := godotenv.Write(values, path); err != nil {
		t.Fatal(err)
	}
	return path, values
}

func TestInitializeUsesRequiredEnvAndPreservesConfiguration(t *testing.T) {
	source, provided := testSettings(t)
	root := t.TempDir()
	if err := initialize(root, source); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(root, "database", "settings.json")
	before, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	var actual settings
	if err := json.Unmarshal(before, &actual); err != nil {
		t.Fatal(err)
	}
	if actual.AdminPassword != provided["POSTGRES_PASSWORD"] || actual.AppPassword != provided["DB_PASSWORD"] || actual.JWTSecret != provided["JWT_SECRET_KEY"] || actual.PIIKey != provided["PII_ENCRYPTION_KEY"] || actual.IndexKey != provided["PII_INDEX_KEY"] || actual.SeedPassword != provided["SEED_PASSWORD"] {
		t.Fatal("Bootstrap did not use the values supplied by .env")
	}
	pgFiles, err := os.ReadDir(filepath.Join(root, "postgres"))
	if err != nil || len(pgFiles) != 1 || pgFiles[0].Name() != "password" {
		t.Fatal("PostgreSQL must receive only its own password")
	}
	if err := initialize(root, source); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(manifest)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("Restart changed the supplied credentials")
	}
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	if initialize(root, source) == nil {
		t.Fatal("Persisted configuration must not bypass the mandatory .env file")
	}
}

func TestInvalidOrChangedEnvIsRejected(t *testing.T) {
	for _, field := range []string{"POSTGRES_PASSWORD", "DB_PASSWORD", "SEED_PASSWORD", "JWT_SECRET_KEY", "PII_ENCRYPTION_KEY", "PII_INDEX_KEY"} {
		t.Run("missing "+field, func(t *testing.T) {
			source, values := testSettings(t)
			delete(values, field)
			if err := godotenv.Write(values, source); err != nil {
				t.Fatal(err)
			}
			if _, err := settingsFromFile(source); err == nil {
				t.Fatal("Missing required value was accepted")
			}
		})
	}
	t.Run("changed encryption key", func(t *testing.T) {
		source, values := testSettings(t)
		root := t.TempDir()
		if err := initialize(root, source); err != nil {
			t.Fatal(err)
		}
		manifest := filepath.Join(root, "database", "settings.json")
		before, _ := os.ReadFile(manifest)
		values["PII_ENCRYPTION_KEY"] = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{3}, 32))
		if err := godotenv.Write(values, source); err != nil {
			t.Fatal(err)
		}
		if initialize(root, source) == nil {
			t.Fatal("Changed encryption key must not silently replace the persisted key")
		}
		after, _ := os.ReadFile(manifest)
		if !bytes.Equal(before, after) {
			t.Fatal("Rejected .env changed the persisted configuration")
		}
	})
}

func TestInitializeRefusesDamagedOrPartialConfiguration(t *testing.T) {
	for _, mode := range []string{"missing runtime", "invalid manifest", "partial"} {
		t.Run(mode, func(t *testing.T) {
			source, _ := testSettings(t)
			root := t.TempDir()
			if mode == "partial" {
				if err := os.MkdirAll(filepath.Join(root, "app"), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, "app", "runtime.env"), []byte("existing"), 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := initialize(root, source); err != nil {
					t.Fatal(err)
				}
				if mode == "missing runtime" {
					if err := os.Remove(filepath.Join(root, "app", "runtime.env")); err != nil {
						t.Fatal(err)
					}
				} else if err := os.WriteFile(filepath.Join(root, "database", "settings.json"), []byte("invalid JSON"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if initialize(root, source) == nil {
				t.Fatal("Damaged configuration must fail without replacing credentials")
			}
		})
	}
}

func TestSuppliedPasswordIsShellQuoted(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("POSIX shell is exercised by the Docker startup test")
	}
	value := "password'with#symbols;$(false)"
	command := exec.Command(sh, "-c", "VALUE="+shellValue(value)+"; printf '%s' \"$VALUE\"")
	actual, err := command.Output()
	if err != nil || string(actual) != value {
		t.Fatal("Supplied password was expanded or modified by the shell")
	}
}
