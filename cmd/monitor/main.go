package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"sshmonitor/internal/app"
	"sshmonitor/internal/storage"
)

func main() {
	dataSource, err := databaseDSN()
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	store, err := storage.Open(ctx, dataSource)
	if err != nil {
		log.Fatalf("initialize PostgreSQL: %v", err)
	}
	defer store.Close()

	if adminPassword := os.Getenv("ADMIN_INITIAL_PASSWORD"); adminPassword != "" {
		adminUsername := envOrDefault("ADMIN_INITIAL_USERNAME", "admin")
		if _, err := app.EnsureInitialAdmin(ctx, store, adminUsername, adminPassword); err != nil {
			log.Fatalf("initialize administrator account: %v", err)
		}
	}

	handler, err := app.New(store)
	if err != nil {
		log.Fatalf("initialize app: %v", err)
	}
	address := os.Getenv("SSHMONITOR_ADDR")
	if address == "" {
		address = "127.0.0.1:8080"
	}
	log.Printf("SSH Monitor listening at http://%s", address)
	if err := http.ListenAndServe(address, handler); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}

func databaseDSN() (string, error) {
	password := os.Getenv("DB_PASSWORD")
	if password == "" {
		return "", errors.New("DB_PASSWORD is required")
	}
	host := envOrDefault("DB_HOST", "localhost")
	port := envOrDefault("DB_PORT", "5432")
	if parsedPort, err := strconv.Atoi(port); err != nil || parsedPort < 1 || parsedPort > 65535 {
		return "", errors.New("DB_PORT must be between 1 and 65535")
	}

	connection := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(envOrDefault("DB_USER", "sshmonitor"), password),
		Host:   net.JoinHostPort(host, port),
		Path:   envOrDefault("DB_NAME", "sshmonitor"),
	}
	query := connection.Query()
	query.Set("sslmode", envOrDefault("DB_SSLMODE", "prefer"))
	connection.RawQuery = query.Encode()
	return connection.String(), nil
}

func envOrDefault(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

