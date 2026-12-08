package backups

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	pgDumpMagic         = "PGDMP"
	outerDumpEntryName  = "db.dump"
	outerFilesEntryName = "files.tar.gz"
)

var (
	backupFilenameRegex = regexp.MustCompile(`^uspb-backup-[0-9]{8}-[0-9]{6}-[0-9a-f]{8}\.uspb\.enc$`)
	archiveSegmentRegex = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
)

// DiskUsage reports capacity metrics for the filesystem containing a path.
type DiskUsage struct {
	TotalBytes  uint64
	FreeBytes   uint64
	UsedBytes   uint64
	UsedPercent float64
}

func asiaColomboLocation() *time.Location {
	if loc, err := time.LoadLocation("Asia/Colombo"); err == nil {
		return loc
	}
	// Sri Lanka observes UTC+05:30 year-round (no DST since 2006).
	return time.FixedZone("Asia/Colombo", 5*3600+30*60)
}

// GenerateBackupFilename returns a canonical encrypted backup filename using
// an Asia/Colombo timestamp and an 8-hex random suffix.
func GenerateBackupFilename(now time.Time) (string, error) {
	var suffix [4]byte
	if _, err := io.ReadFull(rand.Reader, suffix[:]); err != nil {
		return "", fmt.Errorf("generate backup filename suffix: %w", err)
	}
	ts := now.In(asiaColomboLocation()).Format("20060102-150405")
	return fmt.Sprintf("uspb-backup-%s-%s.uspb.enc", ts, hex.EncodeToString(suffix[:])), nil
}

// ValidateBackupFilename enforces the strict backup filename pattern and rejects
// separators, traversal sequences, drive prefixes, and control characters.
func ValidateBackupFilename(name string) error {
	if name == "" {
		return errors.New("backup filename must not be empty")
	}
	if strings.ContainsAny(name, `/\:`) || strings.ContainsRune(name, '\x00') || strings.Contains(name, "..") {
		return errors.New("invalid backup filename: path traversal or separators are not allowed")
	}
	if filepath.Base(name) != name || !backupFilenameRegex.MatchString(name) {
		return fmt.Errorf("invalid backup filename %q", name)
	}
	return nil
}

// SafeJoinBackupDir validates name and guarantees the resolved path remains strictly inside dir.
func SafeJoinBackupDir(dir, name string) (string, error) {
	if err := ValidateBackupFilename(name); err != nil {
		return "", err
	}
	if strings.TrimSpace(dir) == "" || strings.ContainsRune(dir, '\x00') {
		return "", errors.New("backup directory must not be empty")
	}

	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("resolve backup directory: %w", err)
	}
	baseDir := absDir
	if realDir, err := filepath.EvalSymlinks(absDir); err == nil {
		baseDir = realDir
	}

	joined := filepath.Clean(filepath.Join(baseDir, name))
	if !isStrictlyWithinDir(baseDir, joined) || filepath.Dir(joined) != baseDir {
		return "", errors.New("resolved backup path escapes backup directory")
	}

	if info, err := os.Lstat(joined); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("backup path must not be a symlink")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("inspect backup path: %w", err)
	}

	return joined, nil
}

// WriteSidecarAtomic writes BackupSidecarMeta to <encPath>.meta.json via temp file + sync + rename.
func WriteSidecarAtomic(encPath string, meta BackupSidecarMeta) error {
	sidecarPath := encPath + ".meta.json"
	dir := filepath.Dir(sidecarPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create sidecar directory: %w", err)
	}

	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal sidecar metadata: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".sidecar-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp sidecar file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp sidecar file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp sidecar file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp sidecar file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp sidecar file: %w", err)
	}
	if err := os.Rename(tmpPath, sidecarPath); err != nil {
		return fmt.Errorf("rename sidecar file: %w", err)
	}
	cleanup = false
	return nil
}

// ReadSidecar reads and parses <encPath>.meta.json.
func ReadSidecar(encPath string) (*BackupSidecarMeta, error) {
	data, err := os.ReadFile(encPath + ".meta.json")
	if err != nil {
		return nil, fmt.Errorf("read sidecar metadata: %w", err)
	}
	var meta BackupSidecarMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, fmt.Errorf("parse sidecar metadata: %w", err)
	}
	return &meta, nil
}

// SHA256File streams path and returns its lowercase hex SHA-256 digest and byte length.
func SHA256File(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, fmt.Errorf("open file for sha256: %w", err)
	}
	defer f.Close()

	hasher := sha256.New()
	n, err := io.Copy(hasher, f)
	if err != nil {
		return "", n, fmt.Errorf("hash file: %w", err)
	}
	return hex.EncodeToString(hasher.Sum(nil)), n, nil
}

// BundleWithExtraDirs writes either a plain copy of dumpPath (when no regular files exist in
// extraDirs) or a tar archive containing db.dump and files.tar.gz.
func BundleWithExtraDirs(dumpPath string, extraDirs []string, outPath string) (includesFiles bool, err error) {
	outDir := filepath.Dir(outPath)
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		return false, fmt.Errorf("create bundle output directory: %w", err)
	}

	tgzTmp, err := os.CreateTemp(outDir, ".files-bundle-*.tar.gz")
	if err != nil {
		return false, fmt.Errorf("create temp files bundle: %w", err)
	}
	tgzPath := tgzTmp.Name()
	defer func() {
		_ = os.Remove(tgzPath)
	}()

	fileCount, err := writeExtraDirsTarGz(tgzTmp, extraDirs)
	if closeErr := tgzTmp.Close(); err == nil && closeErr != nil {
		err = fmt.Errorf("close temp files bundle: %w", closeErr)
	}
	if err != nil {
		return false, err
	}

	if fileCount == 0 {
		if err := copyFileAtomic(dumpPath, outPath); err != nil {
			return false, fmt.Errorf("copy plain dump payload: %w", err)
		}
		return false, nil
	}

	if err := writeOuterPayloadTarAtomic(dumpPath, tgzPath, outPath); err != nil {
		return false, err
	}
	return true, nil
}

func writeExtraDirsTarGz(dst io.Writer, extraDirs []string) (int, error) {
	gw := gzip.NewWriter(dst)
	tw := tar.NewWriter(gw)
	fileCount := 0

	for idx, rawDir := range extraDirs {
		dir := strings.TrimSpace(rawDir)
		if dir == "" {
			continue
		}
		info, err := os.Lstat(dir)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return 0, fmt.Errorf("stat extra dir %q: %w", dir, err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			continue
		}

		rootLabel := fmt.Sprintf("%d-%s", idx, sanitizeArchiveSegment(filepath.Base(filepath.Clean(dir))))
		err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, werr error) error {
			if werr != nil {
				return werr
			}
			if d.Type()&os.ModeSymlink != 0 {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.IsDir() && !d.Type().IsRegular() {
				return nil
			}

			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return err
			}
			if rel == "." {
				return nil
			}
			archivePath := path.Join(rootLabel, filepath.ToSlash(rel))
			if _, err := validateArchiveEntryPath(archivePath); err != nil {
				return fmt.Errorf("unsafe extra dir entry %q: %w", archivePath, err)
			}

			finfo, err := d.Info()
			if err != nil {
				return err
			}

			if d.IsDir() {
				hdr := &tar.Header{
					Name:     archivePath + "/",
					Typeflag: tar.TypeDir,
					Mode:     0o700,
					ModTime:  finfo.ModTime(),
				}
				return tw.WriteHeader(hdr)
			}

			hdr := &tar.Header{
				Name:     archivePath,
				Typeflag: tar.TypeReg,
				Mode:     0o600,
				Size:     finfo.Size(),
				ModTime:  finfo.ModTime(),
			}
			if err := tw.WriteHeader(hdr); err != nil {
				return err
			}
			f, err := os.Open(p)
			if err != nil {
				return err
			}
			copied, copyErr := io.Copy(tw, f)
			closeErr := f.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
			if copied != finfo.Size() {
				return fmt.Errorf("file size changed while archiving %q", p)
			}
			fileCount++
			return nil
		})
		if err != nil {
			_ = tw.Close()
			_ = gw.Close()
			return 0, fmt.Errorf("archive extra dir %q: %w", dir, err)
		}
	}

	if err := tw.Close(); err != nil {
		_ = gw.Close()
		return 0, fmt.Errorf("finalize files tar: %w", err)
	}
	if err := gw.Close(); err != nil {
		return 0, fmt.Errorf("finalize files gzip: %w", err)
	}
	return fileCount, nil
}

func writeOuterPayloadTarAtomic(dumpPath, tgzPath, outPath string) error {
	outDir := filepath.Dir(outPath)
	tmp, err := os.CreateTemp(outDir, ".payload-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp payload tar: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp payload tar: %w", err)
	}

	tw := tar.NewWriter(tmp)
	if err := addRegularFileToTar(tw, dumpPath, outerDumpEntryName); err != nil {
		_ = tw.Close()
		_ = tmp.Close()
		return fmt.Errorf("add %s to payload tar: %w", outerDumpEntryName, err)
	}
	if err := addRegularFileToTar(tw, tgzPath, outerFilesEntryName); err != nil {
		_ = tw.Close()
		_ = tmp.Close()
		return fmt.Errorf("add %s to payload tar: %w", outerFilesEntryName, err)
	}
	if err := tw.Close(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("close payload tar writer: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp payload tar: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp payload tar: %w", err)
	}
	if err := os.Rename(tmpPath, outPath); err != nil {
		return fmt.Errorf("rename payload tar: %w", err)
	}
	cleanup = false
	return nil
}

func addRegularFileToTar(tw *tar.Writer, srcPath, entryName string) error {
	info, err := os.Stat(srcPath)
	if err != nil {
		return err
	}
	hdr := &tar.Header{
		Name:     entryName,
		Typeflag: tar.TypeReg,
		Mode:     0o600,
		Size:     info.Size(),
		ModTime:  info.ModTime(),
	}
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer f.Close()
	n, err := io.Copy(tw, f)
	if err != nil {
		return err
	}
	if n != info.Size() {
		return fmt.Errorf("copied %d bytes, expected %d", n, info.Size())
	}
	return nil
}

// UnbundleBackupPayload extracts either a plain pg_dump custom archive (PGDMP magic)
// or a wrapped tar payload (db.dump + optional files.tar.gz).
// It rejects traversal paths, absolute paths, drive letters, backslashes, symlinks,
// hardlinks, and special device/FIFO entries in both outer and nested archives.
func UnbundleBackupPayload(payloadPath, dumpOutPath, filesStageDir string) (extractedFiles bool, err error) {
	f, err := os.Open(payloadPath)
	if err != nil {
		return false, fmt.Errorf("open backup payload: %w", err)
	}
	defer f.Close()

	var magic [len(pgDumpMagic)]byte
	n, readErr := io.ReadFull(f, magic[:])
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		return false, fmt.Errorf("read backup payload magic: %w", readErr)
	}
	if n == len(pgDumpMagic) && bytes.Equal(magic[:], []byte(pgDumpMagic)) {
		if err := copyFileAtomic(payloadPath, dumpOutPath); err != nil {
			return false, fmt.Errorf("extract plain pg_dump payload: %w", err)
		}
		return false, nil
	}

	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return false, fmt.Errorf("rewind backup payload: %w", err)
	}

	dumpDir := filepath.Dir(dumpOutPath)
	if err := os.MkdirAll(dumpDir, 0o700); err != nil {
		return false, fmt.Errorf("create dump output directory: %w", err)
	}

	var (
		dumpTmpPath string
		tgzTmpPath  string
		sawDump     bool
		sawFiles    bool
	)
	defer func() {
		if dumpTmpPath != "" {
			_ = os.Remove(dumpTmpPath)
		}
		if tgzTmpPath != "" {
			_ = os.Remove(tgzTmpPath)
		}
	}()

	tr := tar.NewReader(f)
	for {
		hdr, terr := tr.Next()
		if terr == io.EOF {
			break
		}
		if terr != nil {
			return false, fmt.Errorf("read backup payload tar: %w", terr)
		}

		if err := validateTarEntryType(hdr.Typeflag, hdr.Name); err != nil {
			return false, err
		}
		cleanName, err := validateArchiveEntryPath(hdr.Name)
		if err != nil {
			return false, err
		}
		if hdr.Typeflag == tar.TypeDir {
			return false, fmt.Errorf("unexpected directory entry %q in backup payload tar", hdr.Name)
		}
		if hdr.Size < 0 {
			return false, fmt.Errorf("negative file size for tar entry %q", hdr.Name)
		}

		switch cleanName {
		case outerDumpEntryName:
			if sawDump {
				return false, fmt.Errorf("duplicate %s entry in backup payload tar", outerDumpEntryName)
			}
			tmpPath, err := writeReaderToTempFile(dumpDir, ".dump-extract-*.tmp", tr, hdr.Size)
			if err != nil {
				return false, fmt.Errorf("extract %s: %w", outerDumpEntryName, err)
			}
			dumpTmpPath = tmpPath
			sawDump = true

		case outerFilesEntryName:
			if sawFiles {
				return false, fmt.Errorf("duplicate %s entry in backup payload tar", outerFilesEntryName)
			}
			tmpPath, err := writeReaderToTempFile(dumpDir, ".files-extract-*.tar.gz", tr, hdr.Size)
			if err != nil {
				return false, fmt.Errorf("extract %s: %w", outerFilesEntryName, err)
			}
			tgzTmpPath = tmpPath
			sawFiles = true

		default:
			return false, fmt.Errorf("unexpected entry %q in backup payload tar", hdr.Name)
		}
	}

	if !sawDump {
		return false, fmt.Errorf("backup payload tar is missing %s", outerDumpEntryName)
	}

	if sawFiles {
		extractedFiles, err = extractFilesTarGz(tgzTmpPath, filesStageDir)
		if err != nil {
			return false, err
		}
	}

	if err := os.Rename(dumpTmpPath, dumpOutPath); err != nil {
		return false, fmt.Errorf("finalize extracted dump: %w", err)
	}
	dumpTmpPath = ""

	return extractedFiles, nil
}

func extractFilesTarGz(tgzPath, filesStageDir string) (bool, error) {
	f, err := os.Open(tgzPath)
	if err != nil {
		return false, fmt.Errorf("open %s: %w", outerFilesEntryName, err)
	}
	defer f.Close()

	gr, err := gzip.NewReader(f)
	if err != nil {
		return false, fmt.Errorf("open %s gzip stream: %w", outerFilesEntryName, err)
	}
	defer gr.Close()

	var stageReal string
	if filesStageDir != "" {
		if err := os.MkdirAll(filesStageDir, 0o700); err != nil {
			return false, fmt.Errorf("create files staging dir: %w", err)
		}
		stageAbs, err := filepath.Abs(filesStageDir)
		if err != nil {
			return false, fmt.Errorf("resolve files staging dir: %w", err)
		}
		stageReal, err = filepath.EvalSymlinks(stageAbs)
		if err != nil {
			return false, fmt.Errorf("evaluate files staging dir symlinks: %w", err)
		}
	}

	tr := tar.NewReader(gr)
	extractedAny := false
	for {
		hdr, terr := tr.Next()
		if terr == io.EOF {
			break
		}
		if terr != nil {
			return false, fmt.Errorf("read %s tar stream: %w", outerFilesEntryName, terr)
		}

		if err := validateTarEntryType(hdr.Typeflag, hdr.Name); err != nil {
			return false, err
		}
		cleanRel, err := validateArchiveEntryPath(hdr.Name)
		if err != nil {
			return false, err
		}
		if cleanRel == "." {
			if hdr.Typeflag == tar.TypeDir {
				continue
			}
			return false, fmt.Errorf("invalid archive entry %q", hdr.Name)
		}

		if stageReal == "" {
			continue
		}

		targetPath := filepath.Clean(filepath.Join(stageReal, filepath.FromSlash(cleanRel)))
		if !isStrictlyWithinDir(stageReal, targetPath) {
			return false, fmt.Errorf("archive entry %q escapes staging directory", hdr.Name)
		}

		if hdr.Typeflag == tar.TypeDir {
			if err := ensureDirNoSymlinks(stageReal, targetPath); err != nil {
				return false, err
			}
			continue
		}

		if hdr.Size < 0 {
			return false, fmt.Errorf("negative file size for archive entry %q", hdr.Name)
		}
		parentDir := filepath.Dir(targetPath)
		if err := ensureDirNoSymlinks(stageReal, parentDir); err != nil {
			return false, err
		}
		if info, err := os.Lstat(targetPath); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return false, fmt.Errorf("refusing to overwrite symlink at %q", cleanRel)
		}

		out, err := os.OpenFile(targetPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return false, fmt.Errorf("create staged file %q: %w", cleanRel, err)
		}
		written, copyErr := io.CopyN(out, tr, hdr.Size)
		closeErr := out.Close()
		if copyErr != nil || written != hdr.Size {
			_ = os.Remove(targetPath)
			return false, fmt.Errorf("extract staged file %q: %w", cleanRel, copyErr)
		}
		if closeErr != nil {
			_ = os.Remove(targetPath)
			return false, fmt.Errorf("close staged file %q: %w", cleanRel, closeErr)
		}
		extractedAny = true
	}

	return extractedAny, nil
}

func validateTarEntryType(typeflag byte, name string) error {
	switch typeflag {
	case tar.TypeReg, tar.TypeRegA, tar.TypeDir:
		return nil
	case tar.TypeSymlink:
		return fmt.Errorf("rejected symlink entry %q in backup archive", name)
	case tar.TypeLink:
		return fmt.Errorf("rejected hardlink entry %q in backup archive", name)
	case tar.TypeChar, tar.TypeBlock, tar.TypeFifo:
		return fmt.Errorf("rejected special device/FIFO entry %q in backup archive", name)
	default:
		return fmt.Errorf("rejected unsupported tar entry type %q for %q", typeflag, name)
	}
}

func validateArchiveEntryPath(raw string) (string, error) {
	if raw == "" || strings.ContainsRune(raw, '\x00') {
		return "", errors.New("rejected empty or NUL-containing path in backup archive")
	}
	if strings.ContainsRune(raw, '\\') {
		return "", fmt.Errorf("rejected backslash path %q in backup archive", raw)
	}
	if strings.HasPrefix(raw, "/") {
		return "", fmt.Errorf("rejected absolute path %q in backup archive", raw)
	}
	if len(raw) >= 2 && isASCIIAlpha(raw[0]) && raw[1] == ':' {
		return "", fmt.Errorf("rejected drive-letter path %q in backup archive", raw)
	}

	trimmed := strings.TrimSuffix(raw, "/")
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == ".." {
			return "", fmt.Errorf("rejected path traversal entry %q in backup archive", raw)
		}
		if strings.ContainsRune(seg, ':') {
			return "", fmt.Errorf("rejected drive/colon segment in %q", raw)
		}
	}

	clean := path.Clean(raw)
	if clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return "", fmt.Errorf("rejected unsafe archive path %q", raw)
	}
	return clean, nil
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isStrictlyWithinDir(baseDir, targetPath string) bool {
	rel, err := filepath.Rel(baseDir, targetPath)
	if err != nil {
		return false
	}
	if rel == "." || rel == ".." || filepath.IsAbs(rel) {
		return false
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func ensureDirNoSymlinks(baseDir, dirPath string) error {
	if dirPath == baseDir {
		return nil
	}
	if !isStrictlyWithinDir(baseDir, dirPath) {
		return fmt.Errorf("directory %q escapes staging root", dirPath)
	}
	rel, err := filepath.Rel(baseDir, dirPath)
	if err != nil {
		return err
	}
	cur := baseDir
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if part == "" || part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if errors.Is(err, os.ErrNotExist) {
			if mkErr := os.Mkdir(cur, 0o700); mkErr != nil {
				return fmt.Errorf("create staging subdirectory: %w", mkErr)
			}
			continue
		}
		if err != nil {
			return fmt.Errorf("inspect staging subdirectory: %w", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errors.New("refusing to traverse symlink inside staging directory")
		}
		if !info.IsDir() {
			return fmt.Errorf("staging path conflict: %q is not a directory", cur)
		}
	}
	return nil
}

func sanitizeArchiveSegment(seg string) string {
	cleaned := strings.Trim(archiveSegmentRegex.ReplaceAllString(seg, "_"), "._-")
	if cleaned == "" || cleaned == ".." {
		return "dir"
	}
	return cleaned
}

func writeReaderToTempFile(dir, pattern string, r io.Reader, expectedSize int64) (string, error) {
	tmp, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return "", err
	}
	n, err := io.CopyN(tmp, r, expectedSize)
	if err != nil || n != expectedSize {
		_ = tmp.Close()
		return "", fmt.Errorf("copy %d bytes (got %d): %w", expectedSize, n, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	cleanup = false
	return tmpPath, nil
}

func copyFileAtomic(srcPath, dstPath string) error {
	dstDir := filepath.Dir(dstPath)
	if err := os.MkdirAll(dstDir, 0o700); err != nil {
		return err
	}
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()

	tmp, err := os.CreateTemp(dstDir, ".copy-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := io.Copy(tmp, src); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dstPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}
