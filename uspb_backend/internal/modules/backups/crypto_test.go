package backups

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testKey(t *testing.T, fill byte) []byte {
	t.Helper()
	key := make([]byte, 32)
	for i := range key {
		key[i] = fill + byte(i)
	}
	return key
}

func testPayload(t *testing.T, size int) []byte {
	t.Helper()
	buf := make([]byte, size)
	if size > 0 {
		if _, err := rand.Read(buf); err != nil {
			t.Fatalf("generate payload: %v", err)
		}
	}
	return buf
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestEncryptDecrypt_RoundTripMultiChunk(t *testing.T) {
	key := testKey(t, 0x10)
	expectedFP := KeyFingerprint(key)
	if len(expectedFP) != 12 {
		t.Fatalf("expected 12-char key fingerprint, got %q (%d)", expectedFP, len(expectedFP))
	}

	cases := []struct {
		name      string
		size      int
		chunkSize int
	}{
		{name: "multi_chunk_5000_1024", size: 5000, chunkSize: 1024},
		{name: "exact_multiple_2048_1024", size: 2048, chunkSize: 1024},
		{name: "empty_payload_0_1024", size: 0, chunkSize: 1024},
		{name: "single_byte_1_1", size: 1, chunkSize: 1},
		{name: "two_bytes_2_1", size: 2, chunkSize: 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plain := testPayload(t, tc.size)
			var encBuf bytes.Buffer

			plainBytes, encBytes, plainSHA, err := EncryptStream(bytes.NewReader(plain), &encBuf, key, tc.chunkSize)
			if err != nil {
				t.Fatalf("EncryptStream failed: %v", err)
			}
			if plainBytes != int64(len(plain)) {
				t.Fatalf("plainBytes=%d, want %d", plainBytes, len(plain))
			}
			if encBytes != int64(encBuf.Len()) {
				t.Fatalf("encBytes=%d, want buffer len %d", encBytes, encBuf.Len())
			}
			if plainSHA != sha256Hex(plain) {
				t.Fatalf("plainSHA=%s, want %s", plainSHA, sha256Hex(plain))
			}

			// Verify exact frame count and that only the last frame carries isFinal=1.
			raw := encBuf.Bytes()
			if len(raw) < 33 {
				t.Fatalf("encrypted output too short: %d", len(raw))
			}
			if string(raw[:8]) != FileMagic {
				t.Fatalf("bad magic: %q", string(raw[:8]))
			}
			offset := 33
			chunks := 0
			for offset < len(raw) {
				if offset+5 > len(raw) {
					t.Fatalf("truncated frame header at offset %d", offset)
				}
				isFinal := raw[offset]
				cipherLen := int(binary.BigEndian.Uint32(raw[offset+1 : offset+5]))
				offset += 5 + cipherLen
				chunks++
				if offset < len(raw) && isFinal != 0 {
					t.Fatalf("non-final chunk %d had isFinal=%d", chunks-1, isFinal)
				}
				if offset == len(raw) && isFinal != 1 {
					t.Fatalf("final chunk %d had isFinal=%d, want 1", chunks-1, isFinal)
				}
			}
			if offset != len(raw) {
				t.Fatalf("frame sizes do not match total length: %d vs %d", offset, len(raw))
			}
			wantChunks := (tc.size + tc.chunkSize - 1) / tc.chunkSize
			if tc.size == 0 {
				wantChunks = 1
			}
			if chunks != wantChunks {
				t.Fatalf("chunks=%d, want %d", chunks, wantChunks)
			}

			var decBuf bytes.Buffer
			gotFP, decBytes, decSHA, err := DecryptStream(bytes.NewReader(encBuf.Bytes()), &decBuf, key)
			if err != nil {
				t.Fatalf("DecryptStream failed: %v", err)
			}
			if gotFP != expectedFP {
				t.Fatalf("headerKeyFP=%s, want %s", gotFP, expectedFP)
			}
			if decBytes != int64(len(plain)) {
				t.Fatalf("decBytes=%d, want %d", decBytes, len(plain))
			}
			if decSHA != plainSHA {
				t.Fatalf("decSHA=%s, want %s", decSHA, plainSHA)
			}
			if !bytes.Equal(decBuf.Bytes(), plain) {
				t.Fatalf("decrypted content mismatch")
			}
		})
	}
}

func TestPeekEncryptedHeader(t *testing.T) {
	key := testKey(t, 0x20)
	plain := testPayload(t, 2500)
	var encBuf bytes.Buffer
	if _, _, _, err := EncryptStream(bytes.NewReader(plain), &encBuf, key, 1024); err != nil {
		t.Fatalf("EncryptStream: %v", err)
	}

	dir := t.TempDir()
	encPath := filepath.Join(dir, "sample.uspb.enc")
	if err := os.WriteFile(encPath, encBuf.Bytes(), 0o600); err != nil {
		t.Fatalf("write enc file: %v", err)
	}

	fp, err := PeekEncryptedHeader(encPath)
	if err != nil {
		t.Fatalf("PeekEncryptedHeader: %v", err)
	}
	if fp != KeyFingerprint(key) {
		t.Fatalf("fp=%s, want %s", fp, KeyFingerprint(key))
	}

	badPath := filepath.Join(dir, "bad.uspb.enc")
	if err := os.WriteFile(badPath, []byte("NOTENC!!12345678901234567890123456"), 0o600); err != nil {
		t.Fatalf("write bad file: %v", err)
	}
	if _, err := PeekEncryptedHeader(badPath); err == nil {
		t.Fatalf("expected error for bad magic")
	}

	shortPath := filepath.Join(dir, "short.uspb.enc")
	if err := os.WriteFile(shortPath, []byte("USPBENC1"), 0o600); err != nil {
		t.Fatalf("write short file: %v", err)
	}
	if _, err := PeekEncryptedHeader(shortPath); err == nil {
		t.Fatalf("expected error for truncated header")
	}
}

func TestDecrypt_WrongKeyRejected(t *testing.T) {
	keyA := testKey(t, 0x01)
	keyB := testKey(t, 0x55)
	plain := testPayload(t, 2048)

	var encBuf bytes.Buffer
	if _, _, _, err := EncryptStream(bytes.NewReader(plain), &encBuf, keyA, 1024); err != nil {
		t.Fatalf("EncryptStream: %v", err)
	}

	var decBuf bytes.Buffer
	_, _, _, err := DecryptStream(bytes.NewReader(encBuf.Bytes()), &decBuf, keyB)
	if err == nil {
		t.Fatalf("expected error for wrong key")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "key mismatch") {
		t.Fatalf("expected plain-English key mismatch error, got: %v", err)
	}
}

func TestDecrypt_BadMagicRejected(t *testing.T) {
	key := testKey(t, 0x30)
	plain := testPayload(t, 128)
	var encBuf bytes.Buffer
	if _, _, _, err := EncryptStream(bytes.NewReader(plain), &encBuf, key, 1024); err != nil {
		t.Fatalf("EncryptStream: %v", err)
	}
	tampered := append([]byte(nil), encBuf.Bytes()...)
	tampered[0] = 'X'

	if _, _, _, err := DecryptStream(bytes.NewReader(tampered), &bytes.Buffer{}, key); err == nil {
		t.Fatalf("expected error for bad magic")
	}
}

func TestDecrypt_InvalidHeaderRejected(t *testing.T) {
	key := testKey(t, 0x35)
	plain := testPayload(t, 128)
	var encBuf bytes.Buffer
	if _, _, _, err := EncryptStream(bytes.NewReader(plain), &encBuf, key, 1024); err != nil {
		t.Fatalf("EncryptStream: %v", err)
	}

	// Unsupported version
	badVer := append([]byte(nil), encBuf.Bytes()...)
	badVer[8] = 99
	if _, _, _, err := DecryptStream(bytes.NewReader(badVer), &bytes.Buffer{}, key); err == nil {
		t.Fatalf("expected error for unsupported version")
	}

	// Zero chunk size
	zeroChunk := append([]byte(nil), encBuf.Bytes()...)
	binary.BigEndian.PutUint32(zeroChunk[9:13], 0)
	if _, _, _, err := DecryptStream(bytes.NewReader(zeroChunk), &bytes.Buffer{}, key); err == nil {
		t.Fatalf("expected error for zero chunk size")
	}

	// Oversized chunk size (> 16 MiB)
	hugeChunk := append([]byte(nil), encBuf.Bytes()...)
	binary.BigEndian.PutUint32(hugeChunk[9:13], 17*1024*1024)
	if _, _, _, err := DecryptStream(bytes.NewReader(hugeChunk), &bytes.Buffer{}, key); err == nil {
		t.Fatalf("expected error for oversized chunk size")
	}
}

func TestDecrypt_TamperedByteRejected(t *testing.T) {
	key := testKey(t, 0x40)
	plain := testPayload(t, 3000)
	var encBuf bytes.Buffer
	if _, _, _, err := EncryptStream(bytes.NewReader(plain), &encBuf, key, 1024); err != nil {
		t.Fatalf("EncryptStream: %v", err)
	}

	// Flip 1 byte in chunk ciphertext.
	tampered := append([]byte(nil), encBuf.Bytes()...)
	tampered[33+5+10] ^= 0x01
	if _, _, _, err := DecryptStream(bytes.NewReader(tampered), &bytes.Buffer{}, key); err == nil {
		t.Fatalf("expected error for tampered ciphertext byte")
	}

	// Flip isFinal flag on first chunk (0 -> 1).
	tamperedFlag := append([]byte(nil), encBuf.Bytes()...)
	tamperedFlag[33] = 1
	if _, _, _, err := DecryptStream(bytes.NewReader(tamperedFlag), &bytes.Buffer{}, key); err == nil {
		t.Fatalf("expected error for tampered isFinal flag")
	}
}

func TestDecrypt_TruncatedStreamRejected(t *testing.T) {
	key := testKey(t, 0x50)
	for _, tc := range []struct {
		name string
		size int
	}{
		{name: "multi_chunk_5000", size: 5000},
		{name: "exact_multiple_2048", size: 2048},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plain := testPayload(t, tc.size)
			var encBuf bytes.Buffer
			if _, _, _, err := EncryptStream(bytes.NewReader(plain), &encBuf, key, 1024); err != nil {
				t.Fatalf("EncryptStream: %v", err)
			}
			raw := encBuf.Bytes()

			// Walk frames and drop the last frame cleanly at its boundary.
			offset := 33
			lastFrameStart := 33
			for offset < len(raw) {
				lastFrameStart = offset
				cipherLen := int(binary.BigEndian.Uint32(raw[offset+1 : offset+5]))
				offset += 5 + cipherLen
			}
			truncated := raw[:lastFrameStart]

			if _, _, _, err := DecryptStream(bytes.NewReader(truncated), &bytes.Buffer{}, key); err == nil {
				t.Fatalf("expected error when trailing chunk is dropped")
			}
		})
	}
}

func TestDecrypt_TrailingDataRejected(t *testing.T) {
	key := testKey(t, 0x60)
	plain := testPayload(t, 1500)
	var encBuf bytes.Buffer
	if _, _, _, err := EncryptStream(bytes.NewReader(plain), &encBuf, key, 1024); err != nil {
		t.Fatalf("EncryptStream: %v", err)
	}
	withTrailing := append(append([]byte(nil), encBuf.Bytes()...), 0xFF)
	if _, _, _, err := DecryptStream(bytes.NewReader(withTrailing), &bytes.Buffer{}, key); err == nil {
		t.Fatalf("expected error for unexpected trailing data")
	}
}
