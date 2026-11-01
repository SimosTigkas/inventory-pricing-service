package main

import (
	"context"
	"database/sql"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/SimosTigkas/inventory-pricing-service/backend/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3"
)

// newTestServer returns a server connected to the test database, with all migrations applied. The pool is closed when the test ends.
func newTestServer(t *testing.T) *server {
	t.Helper()

	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Fatal("TEST_DATABASE_URL is not set")
	}
	// resetDB empties tables, so never let it run against the dev database.
	if !strings.Contains(url, "_test") {
		t.Fatalf("TEST_DATABASE_URL must point at a test database, got %q", url)
	}

	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatalf("open migration db: %v", err)
	}
	defer db.Close()

	goose.SetBaseFS(migrations.FS)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatalf("set goose dialect: %v", err)
	}
	if err := goose.Up(db, "."); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("create pool: %v", err)
	}
	t.Cleanup(pool.Close)

	return &server{pool: pool}
}

// resetDB empties the tables so each test case starts clean.
func resetDB(t *testing.T, s *server) {
	t.Helper()

	_, err := s.pool.Exec(context.Background(), `TRUNCATE items RESTART IDENTITY CASCADE`)
	if err != nil {
		t.Fatalf("reset database: %v", err)
	}
}

func postItem(t *testing.T, s *server, body string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest("POST", "/items", strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.handleCreateItem(rec, req)
	return rec
}
