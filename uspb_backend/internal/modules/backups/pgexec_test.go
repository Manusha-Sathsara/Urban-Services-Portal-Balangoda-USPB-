package backups

import (
	"strings"
	"testing"
)

func TestCountTablesInTOC(t *testing.T) {
	toc := strings.Join([]string{
		"; Archive created at 2026-12-13 21:00:00 +0530",
		"1; 1259 16385 TABLE public users uspb_app",
		"2; 1259 16390 TABLE public backup_settings uspb_app",
		"3; 1259 16395 TABLE public backup_records uspb_app",
		"4; 0 16385 TABLE DATA public users uspb_app",
		"5; 0 16390 TABLE DATA public backup_settings uspb_app",
		"6; 1259 16400 INDEX public idx_backup_records_created_at uspb_app",
		"",
	}, "\n")

	if got := countTablesInTOC(toc); got != 3 {
		t.Fatalf("expected 3 TABLE entries (excluding TABLE DATA and comments), got %d", got)
	}
	if got := countTablesInTOC("; empty archive\n"); got != 0 {
		t.Fatalf("expected 0 TABLE entries for empty TOC, got %d", got)
	}
}

func TestBuildPGEnv(t *testing.T) {
	t.Setenv("PGPASSWORD", "stale-secret")
	t.Setenv("PGSSLMODE", "disable")
	t.Setenv("USPB_TEST_KEEP", "kept-value")

	env := buildPGEnv("fresh-secret", "require")

	var pwCount, sslCount, keepCount int
	var gotPW, gotSSL, gotKeep string
	for _, entry := range env {
		k, v, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		switch {
		case strings.EqualFold(k, "PGPASSWORD"):
			pwCount++
			gotPW = v
		case strings.EqualFold(k, "PGSSLMODE"):
			sslCount++
			gotSSL = v
		case k == "USPB_TEST_KEEP":
			keepCount++
			gotKeep = v
		}
	}

	if pwCount != 1 || gotPW != "fresh-secret" {
		t.Fatalf("expected exactly one PGPASSWORD=fresh-secret, got count=%d value=%q", pwCount, gotPW)
	}
	if sslCount != 1 || gotSSL != "require" {
		t.Fatalf("expected exactly one PGSSLMODE=require, got count=%d value=%q", sslCount, gotSSL)
	}
	if keepCount != 1 || gotKeep != "kept-value" {
		t.Fatalf("expected unrelated env var preserved, got count=%d value=%q", keepCount, gotKeep)
	}
}
