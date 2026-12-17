package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
)

type Config struct {
	Host      string
	Port      string
	JWTSecret string
	Database  DatabaseConfig
	DataDir   string // absolute path to the data directory
	UploadDir string
}

type DatabaseConfig struct {
	DSN  string
	Path string // absolute path to the SQLite database file (used for backups)
}

func Load() (*Config, error) {
	dataDir := envOrDefault("DATA_DIR", "data")
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		abs = dataDir
	}
	os.MkdirAll(abs, 0755)

	dbPath := filepath.Join(abs, "now-and-again.db")
	// SQLite 并发优化：WAL 模式允许读写并发，busy_timeout 等待而非立即报 BUSY
	dbDSN := dbPath + "?_journal_mode=WAL&_busy_timeout=5000"
	uploadDir := filepath.Join(abs, "uploads")

	jwtSecret, err := resolveJWTSecret(abs)
	if err != nil {
		return nil, fmt.Errorf("resolve jwt secret: %w", err)
	}

	cfg := &Config{
		Host:      envOrDefault("HOST", ""),
		Port:      envOrDefault("PORT", "8080"),
		JWTSecret: jwtSecret,
		Database: DatabaseConfig{
			DSN:  dbDSN,
			Path: dbPath,
		},
		DataDir:   abs,
		UploadDir: uploadDir,
	}
	return cfg, nil
}

// resolveJWTSecret returns the JWT signing key.
// Priority: 1) NA_JWT_SECRET env var  2) .jwt_secret file in dataDir  3) auto-generate and persist.
func resolveJWTSecret(dataDir string) (string, error) {
	if s := envOrEmpty("JWT_SECRET"); s != "" {
		return s, nil
	}

	secretFile := filepath.Join(dataDir, ".jwt_secret")
	if data, err := os.ReadFile(secretFile); err == nil && len(data) > 0 {
		return string(data), nil
	}

	// Auto-generate a random 64-byte secret
	bytes := make([]byte, 64)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("generate random secret: %w", err)
	}
	secret := hex.EncodeToString(bytes)

	if err := os.WriteFile(secretFile, []byte(secret), 0600); err != nil {
		return "", fmt.Errorf("write jwt secret file: %w", err)
	}

	fmt.Printf("🔐 JWT secret auto-generated and saved to %s\n", secretFile)
	return secret, nil
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv("NA_" + key); v != "" {
		return v
	}
	return fallback
}

func envOrEmpty(key string) string {
	return os.Getenv("NA_" + key)
}

// BaseDir returns the data directory or current directory.
func (c *Config) BaseDir() string {
	dir := filepath.Dir(c.Database.DSN)
	if dir == "." {
		return "."
	}
	return dir
}
