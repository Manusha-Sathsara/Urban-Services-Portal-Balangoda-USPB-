package backups

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestGenerateAndValidateBackupFilename(t *testing.T) {
	now := time.Date(2026, 12, 8, 16, 35, 0, 0, time.UTC) // 22:05:00 Asia/Colombo
	name, err := GenerateBackupFilename(now)
	if err != nil {
		t.Fatalf("GenerateBackupFilename: %v", err)
	}
	if !strings.Contains(name, "20261208-220500") {
		t.Fatalf("expected Asia/Colombo timestamp 20261208-220500 in %q", name)
	}
	if err := ValidateBackupFilename(name); err != nil {
		t.Fatalf("ValidateBackupFilename(%q) failed: %v", name, err)
	}
}

func TestValidateBackupFilename_TraversalRejected(t *testing.T) {
	badNames := []string{
		"",
		"../x.uspb.enc",
		"a/b.uspb.enc",
		`a\b.uspb.enc`,
		"bad.sql",
		`C:\evil.uspb.enc`,
		"uspb-backup-20261208-220500-ABCDEF12.uspb.enc",
		"uspb-backup-20261208-220500-12345678.uspb.enc/..",
		"uspb-backup-20261208-220500-12345678.uspb.enc\x00",
	}
	for _, name := range badNames {
		if err := ValidateBackupFilename(name); err == nil {
			t.Errorf("ValidateBackupFilename(%q) = nil, want error", name)
		}
	}
}

func TestSafeJoinBackupDir(t *testing.T) {
	dir := t.TempDir()
	name := "uspb-backup-20261208-220500-a1b2c3d4.uspb.enc"

	got, err := SafeJoinBackupDir(dir, name)
	if err != nil {
		t.Fatalf("SafeJoinBackupDir valid: %v", err)
	}
	if filepath.Base(got) != name {
		t.Fatalf("got base %q, want %q", filepath.Base(got), name)
	}

	rel, err := filepath.Rel(dir, got)
	if err != nil || strings.HasPrefix(rel, "..") {
		t.Fatalf("path escaped dir: rel=%q err=%v", rel, err)
	}

	for _, bad := range []string{"../x.uspb.enc", "a/b.uspb.enc", `a\b.uspb.enc`, `C:\evil.uspb.enc`} {
		if _, err := SafeJoinBackupDir(dir, bad); err == nil {
			t.Errorf("SafeJoinBackupDir(%q) = nil, want error", bad)
		}
	}
}

func TestSidecarAtomicRoundTrip(t *testing.T) {
	dir := t.TempDir()
	encPath := filepath.Join(dir, "uspb-backup-20261208-220500-a1b2c3d4.uspb.enc")
	completed := time.Date(2026, 12, 8, 16, 36, 0, 0, time.UTC)
	verified := completed.Add(5 * time.Second)

	want := BackupSidecarMeta{
		ID:                uuid.New(),
		Filename:          filepath.Base(encPath),
		TriggerType:       TriggerManual,
		Encrypted:         true,
		KeyFingerprint:    "0123456789ab",
		PlainSizeBytes:    4096,
		EncSizeBytes:      4200,
		PlainSHA256:       strings.Repeat("a", 64),
		EncSHA256:         strings.Repeat("b", 64),
		IncludesFiles:     true,
		PGVersion:         "16.4",
		SchemaTableCount:  12,
		SchemaVersion:     "000011",
		AppliedMigrations: []string{"000001", "000011"},
		OffsiteKey:        "uspb-backups/2026/12/test.uspb.enc",
		VerifiedAt:        &verified,
		CreatedAt:         completed.Add(-10 * time.Second),
		CompletedAt:       &completed,
	}

	if err := WriteSidecarAtomic(encPath, want); err != nil {
		t.Fatalf("WriteSidecarAtomic: %v", err)
	}
	got, err := ReadSidecar(encPath)
	if err != nil {
		t.Fatalf("ReadSidecar: %v", err)
	}
	if got.ID != want.ID || got.Filename != want.Filename || got.KeyFingerprint != want.KeyFingerprint {
		t.Fatalf("sidecar mismatch: got=%+v want=%+v", got, want)
	}
	if got.PlainSizeBytes != want.PlainSizeBytes || got.IncludesFiles != want.IncludesFiles || got.SchemaVersion != want.SchemaVersion {
		t.Fatalf("sidecar fields mismatch: got=%+v want=%+v", got, want)
	}
	if len(got.AppliedMigrations) != 2 || got.AppliedMigrations[1] != "000011" {
		t.Fatalf("AppliedMigrations mismatch: %+v", got.AppliedMigrations)
	}
}

func TestSHA256File(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "blob.bin")
	content := []byte("balangoda-urban-services-portal")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	sum, n, err := SHA256File(path)
	if err != nil {
		t.Fatalf("SHA256File: %v", err)
	}
	if n != int64(len(content)) {
		t.Fatalf("size=%d, want %d", n, len(content))
	}
	if sum != sha256Hex(content) {
		t.Fatalf("sha=%s, want %s", sum, sha256Hex(content))
	}
}

func TestBundleAndUnbundle_PlainDumpAndExtraDirs(t *testing.T) {
	dir := t.TempDir()
	dumpContent := []byte("PGDMP\x01\x0e\x00test-custom-dump-payload")
	dumpPath := filepath.Join(dir, "source.dump")
	if err := os.WriteFile(dumpPath, dumpContent, 0o600); err != nil {
		t.Fatalf("write dump: %v", err)
	}

	// Plain dump with no existing/non-empty extra dirs.
	plainBundle := filepath.Join(dir, "plain.payload")
	includes, err := BundleWithExtraDirs(dumpPath, []string{filepath.Join(dir, "missing")}, plainBundle)
	if err != nil {
		t.Fatalf("BundleWithExtraDirs plain: %v", err)
	}
	if includes {
		t.Fatalf("expected includesFiles=false for missing extra dir")
	}

	dumpOut1 := filepath.Join(dir, "out1.dump")
	stage1 := filepath.Join(dir, "stage1")
	extracted, err := UnbundleBackupPayload(plainBundle, dumpOut1, stage1)
	if err != nil {
		t.Fatalf("UnbundleBackupPayload plain: %v", err)
	}
	if extracted {
		t.Fatalf("expected extractedFiles=false for plain PGDMP")
	}
	gotDump1, err := os.ReadFile(dumpOut1)
	if err != nil || !bytes.Equal(gotDump1, dumpContent) {
		t.Fatalf("plain dump mismatch: err=%v", err)
	}

	// Bundle with real extra directory files.
	extraDir := filepath.Join(dir, "uploads")
	nestedDir := filepath.Join(extraDir, "2026")
	if err := os.MkdirAll(nestedDir, 0o700); err != nil {
		t.Fatalf("mkdir extra: %v", err)
	}
	assetContent := []byte("receipt-pdf-bytes")
	if err := os.WriteFile(filepath.Join(nestedDir, "receipt.pdf"), assetContent, 0o600); err != nil {
		t.Fatalf("write asset: %v", err)
	}

	wrappedBundle := filepath.Join(dir, "wrapped.payload")
	includes, err = BundleWithExtraDirs(dumpPath, []string{extraDir}, wrappedBundle)
	if err != nil {
		t.Fatalf("BundleWithExtraDirs wrapped: %v", err)
	}
	if !includes {
		t.Fatalf("expected includesFiles=true when extra dir has files")
	}

	dumpOut2 := filepath.Join(dir, "out2.dump")
	stage2 := filepath.Join(dir, "stage2")
	extracted, err = UnbundleBackupPayload(wrappedBundle, dumpOut2, stage2)
	if err != nil {
		t.Fatalf("UnbundleBackupPayload wrapped: %v", err)
	}
	if !extracted {
		t.Fatalf("expected extractedFiles=true for wrapped bundle")
	}
	gotDump2, err := os.ReadFile(dumpOut2)
	if err != nil || !bytes.Equal(gotDump2, dumpContent) {
		t.Fatalf("wrapped dump mismatch: err=%v", err)
	}
	foundAsset := false
	err = filepath.WalkDir(stage2, func(p string, d os.DirEntry, werr error) error {
		if werr != nil || d.IsDir() {
			return werr
		}
		if d.Name() == "receipt.pdf" {
			data, rerr := os.ReadFile(p)
			if rerr != nil {
				return rerr
			}
			if bytes.Equal(data, assetContent) {
				foundAsset = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk stage2: %v", err)
	}
	if !foundAsset {
		t.Fatalf("expected receipt.pdf to be extracted into staging dir")
	}
}

func buildMaliciousTar(t *testing.T, entries []tar.Header, bodies [][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for i, hdr := range entries {
		h := hdr
		if h.Mode == 0 {
			h.Mode = 0o600
		}
		if h.Typeflag == tar.TypeReg || h.Typeflag == 0 {
			h.Size = int64(len(bodies[i]))
		}
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatalf("WriteHeader(%q): %v", h.Name, err)
		}
		if h.Typeflag == tar.TypeReg || h.Typeflag == 0 {
			if _, err := tw.Write(bodies[i]); err != nil {
				t.Fatalf("Write(%q): %v", h.Name, err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar Close: %v", err)
	}
	return buf.Bytes()
}

func gzipBytes(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	if _, err := gw.Write(data); err != nil {
		t.Fatalf("gzip Write: %v", err)
	}
	if err := gw.Close(); err != nil {
		t.Fatalf("gzip Close: %v", err)
	}
	return buf.Bytes()
}

func TestUnbundleBackupPayload_RejectsZipSlipAndSymlinks(t *testing.T) {
	dumpBytes := []byte("PGDMP\x01\x0e\x00safe")
	badEntries := []struct {
		name string
		hdr  tar.Header
		body []byte
	}{
		{name: "dotdot", hdr: tar.Header{Name: "../evil", Typeflag: tar.TypeReg}, body: []byte("pwn")},
		{name: "abs_unix", hdr: tar.Header{Name: "/etc/passwd", Typeflag: tar.TypeReg}, body: []byte("pwn")},
		{name: "backslash", hdr: tar.Header{Name: `dir\evil`, Typeflag: tar.TypeReg}, body: []byte("pwn")},
		{name: "drive_letter", hdr: tar.Header{Name: `C:/evil`, Typeflag: tar.TypeReg}, body: []byte("pwn")},
		{name: "symlink", hdr: tar.Header{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"}},
		{name: "hardlink", hdr: tar.Header{Name: "hlink", Typeflag: tar.TypeLink, Linkname: "db.dump"}},
		{name: "fifo", hdr: tar.Header{Name: "pipe", Typeflag: tar.TypeFifo}},
	}

	for _, tc := range badEntries {
		t.Run("outer_"+tc.name, func(t *testing.T) {
			root := t.TempDir()
			stage := filepath.Join(root, "stage")
			dumpOut := filepath.Join(root, "out.dump")
			payloadPath := filepath.Join(root, "bad.tar")
			evilOutside := filepath.Join(root, "evil")

			raw := buildMaliciousTar(t,
				[]tar.Header{{Name: "db.dump", Typeflag: tar.TypeReg}, tc.hdr},
				[][]byte{dumpBytes, tc.body},
			)
			if err := os.WriteFile(payloadPath, raw, 0o600); err != nil {
				t.Fatalf("write payload: %v", err)
			}
			if _, err := UnbundleBackupPayload(payloadPath, dumpOut, stage); err == nil {
				t.Fatalf("expected error for outer tar entry %s", tc.name)
			}
			if _, err := os.Stat(evilOutside); !os.IsNotExist(err) {
				t.Fatalf("evil file escaped staging dir!")
			}
		})

		t.Run("nested_"+tc.name, func(t *testing.T) {
			root := t.TempDir()
			stage := filepath.Join(root, "stage")
			dumpOut := filepath.Join(root, "out.dump")
			payloadPath := filepath.Join(root, "bad_nested.tar")
			evilOutside := filepath.Join(root, "evil")

			innerTar := buildMaliciousTar(t, []tar.Header{tc.hdr}, [][]byte{tc.body})
			innerTGZ := gzipBytes(t, innerTar)
			outerTar := buildMaliciousTar(t,
				[]tar.Header{
					{Name: "db.dump", Typeflag: tar.TypeReg},
					{Name: "files.tar.gz", Typeflag: tar.TypeReg},
				},
				[][]byte{dumpBytes, innerTGZ},
			)
			if err := os.WriteFile(payloadPath, outerTar, 0o600); err != nil {
				t.Fatalf("write payload: %v", err)
			}
			if _, err := UnbundleBackupPayload(payloadPath, dumpOut, stage); err == nil {
				t.Fatalf("expected error for nested files.tar.gz entry %s", tc.name)
			}
			if _, err := os.Stat(evilOutside); !os.IsNotExist(err) {
				t.Fatalf("evil file escaped staging dir!")
			}
		})
	}
}

func TestGetDiskUsage_TempDir(t *testing.T) {
	usage, err := GetDiskUsage(t.TempDir())
	if err != nil {
		t.Fatalf("GetDiskUsage: %v", err)
	}
	if usage.TotalBytes == 0 {
		t.Fatalf("expected TotalBytes > 0, got %+v", usage)
	}
	if usage.FreeBytes > usage.TotalBytes {
		t.Fatalf("FreeBytes (%d) > TotalBytes (%d)", usage.FreeBytes, usage.TotalBytes)
	}
	if usage.UsedPercent < 0 || usage.UsedPercent > 100 {
		t.Fatalf("UsedPercent out of range: %f", usage.UsedPercent)
	}
}
