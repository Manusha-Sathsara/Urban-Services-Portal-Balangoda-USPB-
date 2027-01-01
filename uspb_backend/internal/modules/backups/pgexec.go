package backups

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/BalangodaUC/uspb_backend/internal/config"
)

const maxPGStderrBytes = 64 * 1024

// PGRunner executes PostgreSQL custom-format dump, archive inspection, and restore operations.
type PGRunner interface {
	Dump(ctx context.Context, outFile string) error
	VerifyArchive(ctx context.Context, archiveFile string) (tableCount int, err error)
	Restore(ctx context.Context, archiveFile string) error
	ToolsAvailable() (dumpOK, restoreOK bool)
}

// ExecPGRunner invokes pg_dump and pg_restore directly via exec.CommandContext without a shell.
type ExecPGRunner struct {
	pgDumpBin       string
	pgRestoreBin    string
	host            string
	port            string
	dbName          string
	sslMode         string
	backupUser      string
	backupPassword  string
	restoreUser     string
	restorePassword string
}

var _ PGRunner = (*ExecPGRunner)(nil)

// NewPGRunner creates an ExecPGRunner from runtime config.
// Passwords are supplied to child processes only via the PGPASSWORD environment variable.
func NewPGRunner(cfg *config.Config) *ExecPGRunner {
	r := &ExecPGRunner{
		pgDumpBin:    "pg_dump",
		pgRestoreBin: "pg_restore",
	}
	if cfg == nil {
		return r
	}

	if v := strings.TrimSpace(cfg.PGDumpBin); v != "" {
		r.pgDumpBin = v
	}
	if v := strings.TrimSpace(cfg.PGRestoreBin); v != "" {
		r.pgRestoreBin = v
	}
	r.host = strings.TrimSpace(cfg.DBHost)
	r.port = strings.TrimSpace(cfg.DBPort)
	r.dbName = strings.TrimSpace(cfg.DBName)
	r.sslMode = strings.TrimSpace(cfg.DBSSLMode)

	r.backupUser = strings.TrimSpace(cfg.BackupDBUser)
	if r.backupUser == "" {
		r.backupUser = strings.TrimSpace(cfg.DBUser)
	}
	r.backupPassword = cfg.BackupDBPassword

	r.restoreUser = strings.TrimSpace(cfg.BackupRestoreDBUser)
	if r.restoreUser == "" {
		r.restoreUser = strings.TrimSpace(cfg.DBUser)
	}
	r.restorePassword = cfg.BackupRestoreDBPassword
	return r
}

// ToolsAvailable reports whether pg_dump and pg_restore can be resolved in PATH or as explicit paths.
func (r *ExecPGRunner) ToolsAvailable() (dumpOK, restoreOK bool) {
	_, errDump := exec.LookPath(r.pgDumpBin)
	_, errRestore := exec.LookPath(r.pgRestoreBin)
	return errDump == nil, errRestore == nil
}

// Dump creates a PostgreSQL custom-format archive (-Fc --no-owner --no-acl) at outFile.
func (r *ExecPGRunner) Dump(ctx context.Context, outFile string) error {
	if strings.TrimSpace(outFile) == "" {
		return errors.New("dump output file path must not be empty")
	}
	args := []string{
		"-w",
		"-h", r.host,
		"-p", r.port,
		"-U", r.backupUser,
		"-d", r.dbName,
		"-Fc",
		"--no-owner",
		"--no-acl",
		"-f", outFile,
	}

	cmd := exec.CommandContext(ctx, r.pgDumpBin, args...)
	cmd.Stdin = nil
	cmd.Env = buildPGEnv(r.backupPassword, r.sslMode)
	stderr := newBoundedBuffer(maxPGStderrBytes)
	cmd.Stderr = stderr

	if err := cmd.Run(); err != nil {
		return formatPGCommandError("pg_dump", err, stderr.String())
	}
	return nil
}

// VerifyArchive inspects a custom-format archive with pg_restore --list and returns the TABLE count.
func (r *ExecPGRunner) VerifyArchive(ctx context.Context, archiveFile string) (int, error) {
	if strings.TrimSpace(archiveFile) == "" {
		return 0, errors.New("archive file path must not be empty")
	}

	cmd := exec.CommandContext(ctx, r.pgRestoreBin, "--list", archiveFile)
	var stdout bytes.Buffer
	stderr := newBoundedBuffer(maxPGStderrBytes)
	cmd.Stdout = &stdout
	cmd.Stderr = stderr

	if err := cmd.Run(); err != nil {
		return 0, formatPGCommandError("pg_restore --list", err, stderr.String())
	}
	return countTablesInTOC(stdout.String()), nil
}

// Restore replays a custom-format archive into the configured database atomically using --single-transaction.
func (r *ExecPGRunner) Restore(ctx context.Context, archiveFile string) error {
	if strings.TrimSpace(archiveFile) == "" {
		return errors.New("archive file path must not be empty")
	}
	args := []string{
		"-w",
		"-h", r.host,
		"-p", r.port,
		"-U", r.restoreUser,
		"-d", r.dbName,
		"--clean",
		"--if-exists",
		"--single-transaction",
		"--no-owner",
		"--no-acl",
		archiveFile,
	}

	cmd := exec.CommandContext(ctx, r.pgRestoreBin, args...)
	cmd.Stdin = nil
	cmd.Env = buildPGEnv(r.restorePassword, r.sslMode)
	stderr := newBoundedBuffer(maxPGStderrBytes)
	cmd.Stderr = stderr

	if err := cmd.Run(); err != nil {
		return formatPGCommandError("pg_restore", err, stderr.String())
	}
	return nil
}

func buildPGEnv(password, sslMode string) []string {
	src := os.Environ()
	out := make([]string, 0, len(src)+2)
	for _, entry := range src {
		key, _, ok := strings.Cut(entry, "=")
		if !ok {
			out = append(out, entry)
			continue
		}
		if strings.EqualFold(key, "PGPASSWORD") {
			continue
		}
		if sslMode != "" && strings.EqualFold(key, "PGSSLMODE") {
			continue
		}
		out = append(out, entry)
	}
	if password != "" {
		out = append(out, "PGPASSWORD="+password)
	}
	if sslMode != "" {
		out = append(out, "PGSSLMODE="+sslMode)
	}
	return out
}

func countTablesInTOC(toc string) int {
	count := 0
	for _, line := range strings.Split(toc, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, ";") {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) >= 4 && fields[3] == "TABLE" {
			if len(fields) >= 5 && fields[4] == "DATA" {
				continue
			}
			count++
		}
	}
	return count
}

func formatPGCommandError(tool string, err error, stderr string) error {
	msg := strings.TrimSpace(stderr)
	if msg == "" {
		return fmt.Errorf("%s failed: %w", tool, err)
	}
	return fmt.Errorf("%s failed: %w (%s)", tool, err, msg)
}

type boundedBuffer struct {
	buf bytes.Buffer
	max int
}

func newBoundedBuffer(max int) *boundedBuffer {
	return &boundedBuffer{max: max}
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	origLen := len(p)
	remaining := b.max - b.buf.Len()
	if remaining > 0 {
		if len(p) > remaining {
			p = p[:remaining]
		}
		_, _ = b.buf.Write(p)
	}
	return origLen, nil
}

func (b *boundedBuffer) String() string {
	return b.buf.String()
}
