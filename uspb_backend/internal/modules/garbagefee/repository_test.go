package garbagefee

import "testing"

func TestNewRepositoryWithEnv_ProductionNilDB(t *testing.T) {
	repo, err := NewRepositoryWithEnv(nil, "production")
	if err == nil {
		t.Fatal("expected error when initializing garbagefee repository with nil db in production, got nil")
	}
	if repo != nil {
		t.Fatalf("expected nil repository when production init fails, got %T", repo)
	}
}

func TestNewRepositoryWithEnv_DevelopmentNilDB(t *testing.T) {
	repo, err := NewRepositoryWithEnv(nil, "development")
	if err != nil {
		t.Fatalf("expected development nil db to succeed with in-memory fallback, got error: %v", err)
	}
	if repo == nil {
		t.Fatal("expected non-nil repository in development")
	}
}
