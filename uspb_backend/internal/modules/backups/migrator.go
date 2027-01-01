package backups

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jmoiron/sqlx"
)

// ListBundledMigrations reads *.up.sql files from migrationsDir sorted lexicographically.
// Exact filename sorting handles duplicate numeric prefixes (e.g. 000002_*) deterministically.
func ListBundledMigrations(migrationsDir string) ([]string, error) {
	dir := strings.TrimSpace(migrationsDir)
	if dir == "" {
		return nil, errors.New("migrations directory must not be empty")
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations directory %q: %w", dir, err)
	}

	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, ".up.sql") {
			files = append(files, name)
		}
	}
	sort.Strings(files)
	return files, nil
}

// CompareSchemas compares a snapshot's recorded migration filenames against the bundled application migrations.
// missingForward contains bundled migrations absent from the snapshot (safe forward upgrade candidates).
// extraInSnapshot contains snapshot migrations absent from the bundled app (snapshot schema is too new).
func CompareSchemas(snapshotMigrations, bundledMigrations []string) (missingForward []string, extraInSnapshot []string) {
	snapSet := make(map[string]struct{}, len(snapshotMigrations))
	for _, raw := range snapshotMigrations {
		if name := strings.TrimSpace(raw); name != "" {
			snapSet[name] = struct{}{}
		}
	}

	bundledSet := make(map[string]struct{}, len(bundledMigrations))
	for _, raw := range bundledMigrations {
		if name := strings.TrimSpace(raw); name != "" {
			bundledSet[name] = struct{}{}
		}
	}

	for name := range bundledSet {
		if _, ok := snapSet[name]; !ok {
			missingForward = append(missingForward, name)
		}
	}
	for name := range snapSet {
		if _, ok := bundledSet[name]; !ok {
			extraInSnapshot = append(extraInSnapshot, name)
		}
	}

	sort.Strings(missingForward)
	sort.Strings(extraInSnapshot)
	return missingForward, extraInSnapshot
}

// ApplyForwardMigrations creates schema_migrations if missing and applies each named .up.sql
// file inside its own database transaction in lexicographic order.
func ApplyForwardMigrations(ctx context.Context, db *sqlx.DB, migrationsDir string, filenames []string) error {
	if len(filenames) == 0 {
		return nil
	}
	if db == nil {
		return errors.New("database handle is required to apply forward migrations")
	}

	dir := strings.TrimSpace(migrationsDir)
	if dir == "" {
		return errors.New("migrations directory must not be empty")
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("resolve migrations directory: %w", err)
	}
	baseDir := absDir
	if realDir, rerr := filepath.EvalSymlinks(absDir); rerr == nil {
		baseDir = realDir
	}

	if _, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			filename TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`); err != nil {
		return fmt.Errorf("ensure schema_migrations table: %w", err)
	}

	sorted := append([]string(nil), filenames...)
	sort.Strings(sorted)

	for _, name := range sorted {
		if err := validateMigrationFilename(name); err != nil {
			return err
		}
		fullPath := filepath.Clean(filepath.Join(baseDir, name))
		if !isStrictlyWithinDir(baseDir, fullPath) || filepath.Dir(fullPath) != baseDir {
			return fmt.Errorf("migration path %q escapes migrations directory", name)
		}
		sqlBytes, err := os.ReadFile(fullPath)
		if err != nil {
			return fmt.Errorf("read migration %q: %w", name, err)
		}

		tx, err := db.BeginTxx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin migration transaction for %q: %w", name, err)
		}

		var alreadyApplied bool
		if err := tx.GetContext(ctx, &alreadyApplied, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE filename = $1)`, name); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("check migration status for %q: %w", name, err)
		}
		if alreadyApplied {
			if err := tx.Commit(); err != nil {
				return fmt.Errorf("commit migration check for %q: %w", name, err)
			}
			continue
		}

		if _, err := tx.ExecContext(ctx, string(sqlBytes)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply forward migration %q: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO schema_migrations (filename, applied_at)
			VALUES ($1, NOW())
			ON CONFLICT (filename) DO NOTHING
		`, name); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record applied migration %q: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit forward migration %q: %w", name, err)
		}
	}
	return nil
}

func validateMigrationFilename(name string) error {
	if name == "" || !strings.HasSuffix(name, ".up.sql") {
		return fmt.Errorf("invalid migration filename %q", name)
	}
	if strings.ContainsAny(name, `/\:`) || strings.ContainsRune(name, '\x00') || strings.Contains(name, "..") || filepath.Base(name) != name {
		return fmt.Errorf("unsafe migration filename %q", name)
	}
	return nil
}

func schemaVersionFromMigrations(migrations []string) string {
	if len(migrations) == 0 {
		return ""
	}
	sorted := append([]string(nil), migrations...)
	sort.Strings(sorted)
	return sorted[len(sorted)-1]
}
