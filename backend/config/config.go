// Package config reads the settings shared by every MangaHub server from
// environment variables. The defaults run everything on one laptop.
package config

import "os"

type Config struct {
	GRPCListen string // address the gRPC server listens on
	CoreAddr   string // address the other servers dial to reach the gRPC server
	HTTPAddr   string // REST API, WebSocket and web UI
	TCPAddr    string // progress sync server
	UDPAddr    string // chapter notification server
	DBPath     string // SQLite file, used by the gRPC server only
	DataDir    string // folder of manga JSON files loaded into the database on start
	JWTSecret  string // shared by every server that checks tokens
	AdminUser  string // admin account created on first start
	AdminPass  string
}

func Load() Config {
	return Config{
		GRPCListen: env("MANGAHUB_GRPC_LISTEN", ":50051"),
		CoreAddr:   env("MANGAHUB_CORE_ADDR", "localhost:50051"),
		HTTPAddr:   env("MANGAHUB_HTTP_ADDR", ":8080"),
		TCPAddr:    env("MANGAHUB_TCP_ADDR", ":9090"),
		UDPAddr:    env("MANGAHUB_UDP_ADDR", ":9091"),
		DBPath:     env("MANGAHUB_DB_PATH", "mangahub.db"),
		DataDir:    env("MANGAHUB_DATA_DIR", "data"),
		JWTSecret:  env("MANGAHUB_JWT_SECRET", "mangahub-dev-secret"),
		AdminUser:  env("MANGAHUB_ADMIN_USER", "admin"),
		AdminPass:  env("MANGAHUB_ADMIN_PASSWORD", "admin123"),
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
