// Package config reads the settings of the MangaHub programs from
// environment variables. The defaults run everything on one laptop with the
// ports suggested by the project specification.
package config

import (
	"os"
	"time"
)

type Config struct {
	// Catalog Service (cmd/catalog)
	CatalogListen string // address the catalog's gRPC server listens on
	CatalogDBPath string // the catalog's SQLite file: the manga table
	DataDir       string // seed JSON files, imported only into an empty catalog

	// Gin backend (cmd/backend)
	CatalogAddr    string        // address the backend dials to reach the catalog
	CatalogTimeout time.Duration // deadline of every backend → catalog call
	HTTPAddr       string        // REST API, WebSocket and web UI
	TCPAddr        string        // progress sync server
	UDPAddr        string        // chapter notification server
	DBPath         string        // the backend's SQLite file: users and libraries
	AdminUser      string        // admin account created on first start
	AdminPass      string

	JWTSecret string // shared by the backend (user tokens) and the catalog (service token)
}

func Load() Config {
	return Config{
		CatalogListen:  env("MANGAHUB_CATALOG_LISTEN", ":9092"),
		CatalogDBPath:  env("MANGAHUB_CATALOG_DB_PATH", "catalog.db"),
		DataDir:        env("MANGAHUB_DATA_DIR", "data"),
		CatalogAddr:    env("MANGAHUB_CATALOG_ADDR", "localhost:9092"),
		CatalogTimeout: duration("MANGAHUB_CATALOG_TIMEOUT", 3*time.Second),
		HTTPAddr:       env("MANGAHUB_HTTP_ADDR", ":8080"),
		TCPAddr:        env("MANGAHUB_TCP_ADDR", ":9090"),
		UDPAddr:        env("MANGAHUB_UDP_ADDR", ":9091"),
		DBPath:         env("MANGAHUB_DB_PATH", "mangahub.db"),
		AdminUser:      env("MANGAHUB_ADMIN_USER", "admin"),
		AdminPass:      env("MANGAHUB_ADMIN_PASSWORD", "admin123"),
		JWTSecret:      env("MANGAHUB_JWT_SECRET", "mangahub-dev-secret"),
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func duration(key string, fallback time.Duration) time.Duration {
	if d, err := time.ParseDuration(os.Getenv(key)); err == nil && d > 0 {
		return d
	}
	return fallback
}
