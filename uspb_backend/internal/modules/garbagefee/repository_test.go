package garbagefee

import (
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
)

func TestNewRepositoryWithEnv_ProductionAndStagingNilDB(t *testing.T) {
	for _, env := range []string{"production", "PRODUCTION", "staging"} {
		repo, err := NewRepositoryWithEnv(nil, env)
		if err == nil {
			t.Fatalf("expected error for APP_ENV=%q with nil db, got nil", env)
		}
		if repo != nil {
			t.Fatalf("expected nil repo for APP_ENV=%q, got %T", env, repo)
		}
	}
}

func TestNewRepositoryWithEnv_DevelopmentAndTestNilDB(t *testing.T) {
	for _, env := range []string{"development", "test"} {
		repo, err := NewRepositoryWithEnv(nil, env)
		if err != nil {
			t.Fatalf("expected APP_ENV=%q nil db to use in-memory store, got %v", env, err)
		}
		if repo == nil {
			t.Fatalf("expected non-nil repository for APP_ENV=%q", env)
		}
	}
}

func TestPostgresRLS_Integration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping live PostgreSQL RLS integration test")
	}
	db, err := sqlx.Connect("pgx", dsn)
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}
	defer db.Close()

	repo, err := NewRepositoryWithEnv(db, "production")
	if err != nil {
		t.Fatalf("init postgres repo: %v", err)
	}
	svc := NewService(repo)
	ctx := t.Context()

	// Unprivileged TEACHER role must be blocked by PostgreSQL FORCE RLS (returns 0 rows).
	teacher := ActorContext{UserID: 0, Role: "TEACHER", IP: "127.0.0.1"}
	list, total, err := svc.ListBusinesses(ctx, teacher, BusinessFilterParams{Page: 1, Limit: 10})
	if err != nil {
		t.Fatalf("teacher list query failed unexpectedly: %v", err)
	}
	if total != 0 || len(list) != 0 {
		t.Fatalf("expected FORCE RLS to hide businesses from TEACHER, got total=%d len=%d", total, len(list))
	}
}
