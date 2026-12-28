package backups

import (
	"slices"
	"testing"
)

func TestCompareSchemas(t *testing.T) {
	snapshot := []string{
		"000001_init_schema.up.sql",
		"000002_auth_security_and_rls.up.sql",
		"000099_future.up.sql",
		"",
	}
	bundled := []string{
		"000002_garbage_fee_schema.up.sql",
		"000001_init_schema.up.sql",
		"000002_auth_security_and_rls.up.sql",
		"000003_schools_table.up.sql",
	}

	missing, extra := CompareSchemas(snapshot, bundled)
	wantMissing := []string{
		"000002_garbage_fee_schema.up.sql",
		"000003_schools_table.up.sql",
	}
	wantExtra := []string{"000099_future.up.sql"}

	if !slices.Equal(missing, wantMissing) {
		t.Fatalf("missingForward mismatch: got %v, want %v", missing, wantMissing)
	}
	if !slices.Equal(extra, wantExtra) {
		t.Fatalf("extraInSnapshot mismatch: got %v, want %v", extra, wantExtra)
	}
}

func TestValidateMigrationFilename(t *testing.T) {
	valid := []string{
		"000001_init_schema.up.sql",
		"000002_auth_security_and_rls.up.sql",
		"000011_backups_system.up.sql",
	}
	for _, name := range valid {
		if err := validateMigrationFilename(name); err != nil {
			t.Errorf("expected valid migration filename %q, got error: %v", name, err)
		}
	}

	invalid := []string{
		"",
		"000001_init_schema.down.sql",
		"../000001_init_schema.up.sql",
		"sub/000001_init_schema.up.sql",
		`sub\000001_init_schema.up.sql`,
		"C:000001_init_schema.up.sql",
		"000001\x00_init_schema.up.sql",
		"000001..up.sql",
	}
	for _, name := range invalid {
		if err := validateMigrationFilename(name); err == nil {
			t.Errorf("expected invalid migration filename %q to be rejected", name)
		}
	}
}
