package backups

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
)

const (
	// FileMagic identifies encrypted USPB backup archives.
	FileMagic = "USPBENC1"
	// FileFormatVersion is the current binary container format version.
	FileFormatVersion byte = 1
	// DefaultChunkSize is the default plaintext chunk size (1 MiB).
	DefaultChunkSize = 1024 * 1024
	// MaxChunkSize bounds the maximum chunk size accepted during encryption and decryption.
	MaxChunkSize = 16 * 1024 * 1024

	aes256KeySize     = 32
	keyFingerprintLen = 12
	noncePrefixLen    = 8
	nonceSize         = 12
	gcmTagSize        = 16
	headerSize        = len(FileMagic) + 1 + 4 + keyFingerprintLen + noncePrefixLen // 33 bytes
	frameHeaderSize   = 1 + 4                                                        // isFinal(1) + cipherLen(4)
	aadSize           = headerSize + 4 + 1                                           // header(33) + chunkIndex(4) + isFinal(1)
)

// KeyFingerprint returns the 12-character lowercase hex SHA-256 prefix of key.
// It matches BackupKeyFingerprint derivation in internal/config.
func KeyFingerprint(key []byte) string {
	sum := sha256.Sum256(key)
	return hex.EncodeToString(sum[:])[:keyFingerprintLen]
}

// EncryptStream encrypts r to w using chunked AES-256-GCM.
//
// Header layout (33 bytes):
//
//	magic(8) || version(1) || chunkSize(4 BE) || keyFP(12) || noncePrefix(8)
//
// Each chunk frame is:
//
//	isFinal(1) || cipherLen(4 BE) || ciphertext(with 16-byte GCM tag)
//
// Per-chunk nonce: noncePrefix(8) || chunkIndex(4 BE).
// Per-chunk AAD: header(33) || chunkIndex(4 BE) || isFinal(1).
//
// Empty inputs and exact-multiple chunk lengths still emit a final frame with isFinal=1
// so stream truncation is always detected during decryption.
func EncryptStream(r io.Reader, w io.Writer, key []byte, chunkSize int) (plainBytes, encBytes int64, plainSHA256 string, err error) {
	if len(key) != aes256KeySize {
		return 0, 0, "", fmt.Errorf("backup encryption key must be %d bytes, got %d", aes256KeySize, len(key))
	}
	if chunkSize == 0 {
		chunkSize = DefaultChunkSize
	}
	if chunkSize < 0 || chunkSize > MaxChunkSize {
		return 0, 0, "", fmt.Errorf("invalid chunk size %d: must be between 1 and %d", chunkSize, MaxChunkSize)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return 0, 0, "", fmt.Errorf("init AES cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return 0, 0, "", fmt.Errorf("init AES-GCM: %w", err)
	}

	var header [headerSize]byte
	copy(header[0:8], FileMagic)
	header[8] = FileFormatVersion
	binary.BigEndian.PutUint32(header[9:13], uint32(chunkSize))
	copy(header[13:25], KeyFingerprint(key))
	if _, err := io.ReadFull(rand.Reader, header[25:33]); err != nil {
		return 0, 0, "", fmt.Errorf("generate nonce prefix: %w", err)
	}

	written, err := w.Write(header[:])
	encBytes += int64(written)
	if err != nil {
		return 0, encBytes, "", fmt.Errorf("write encrypted header: %w", err)
	}

	hasher := sha256.New()
	plainBuf := make([]byte, chunkSize)
	ctBuf := make([]byte, 0, chunkSize+gcmTagSize)

	var (
		pending     [1]byte
		hasPending  bool
		chunkIndex  uint32
		nonce       [nonceSize]byte
		aad         [aadSize]byte
		frameHeader [frameHeaderSize]byte
	)
	copy(nonce[0:8], header[25:33])
	copy(aad[0:headerSize], header[:])

	for {
		offset := 0
		if hasPending {
			plainBuf[0] = pending[0]
			hasPending = false
			offset = 1
		}

		isFinal := false
		if offset < chunkSize {
			n, rerr := io.ReadFull(r, plainBuf[offset:])
			offset += n
			if rerr == io.EOF || rerr == io.ErrUnexpectedEOF {
				isFinal = true
			} else if rerr != nil {
				return plainBytes, encBytes, "", fmt.Errorf("read plaintext stream: %w", rerr)
			}
		}

		if !isFinal {
			// Peek 1 byte so exact-multiple inputs mark their real last chunk with isFinal=1.
			pn, perr := io.ReadFull(r, pending[:])
			if pn == 1 {
				hasPending = true
			} else if perr == io.EOF {
				isFinal = true
			} else if perr != nil {
				return plainBytes, encBytes, "", fmt.Errorf("peek plaintext stream: %w", perr)
			}
		}

		chunk := plainBuf[:offset]
		if len(chunk) > 0 {
			_, _ = hasher.Write(chunk)
			plainBytes += int64(len(chunk))
		}

		var finalByte byte
		if isFinal {
			finalByte = 1
		}

		binary.BigEndian.PutUint32(nonce[8:12], chunkIndex)
		binary.BigEndian.PutUint32(aad[headerSize:headerSize+4], chunkIndex)
		aad[headerSize+4] = finalByte

		ct := gcm.Seal(ctBuf[:0], nonce[:], chunk, aad[:])
		ctBuf = ct

		frameHeader[0] = finalByte
		binary.BigEndian.PutUint32(frameHeader[1:5], uint32(len(ct)))

		written, err = w.Write(frameHeader[:])
		encBytes += int64(written)
		if err != nil {
			return plainBytes, encBytes, "", fmt.Errorf("write frame header: %w", err)
		}

		written, err = w.Write(ct)
		encBytes += int64(written)
		if err != nil {
			return plainBytes, encBytes, "", fmt.Errorf("write encrypted chunk %d: %w", chunkIndex, err)
		}

		if isFinal {
			return plainBytes, encBytes, hex.EncodeToString(hasher.Sum(nil)), nil
		}
		if chunkIndex == math.MaxUint32 {
			return plainBytes, encBytes, "", errors.New("encrypted stream exceeds maximum chunk index")
		}
		chunkIndex++
	}
}

// DecryptStream verifies and decrypts a chunked AES-256-GCM stream written by EncryptStream.
func DecryptStream(r io.Reader, w io.Writer, key []byte) (headerKeyFP string, plainBytes int64, plainSHA256 string, err error) {
	if len(key) != aes256KeySize {
		return "", 0, "", fmt.Errorf("backup encryption key must be %d bytes, got %d", aes256KeySize, len(key))
	}

	var header [headerSize]byte
	chunkSize, headerKeyFP, err := readAndValidateHeader(r, &header)
	if err != nil {
		return "", 0, "", err
	}

	expectedFP := KeyFingerprint(key)
	if subtle.ConstantTimeCompare([]byte(headerKeyFP), []byte(expectedFP)) != 1 {
		displayFP := headerKeyFP
		if !isLowerHex(displayFP) {
			displayFP = fmt.Sprintf("%q", displayFP)
		}
		return headerKeyFP, 0, "", fmt.Errorf(
			"backup encryption key mismatch: archive expects key fingerprint %s, but configured key is %s",
			displayFP, expectedFP,
		)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return headerKeyFP, 0, "", fmt.Errorf("init AES cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return headerKeyFP, 0, "", fmt.Errorf("init AES-GCM: %w", err)
	}

	hasher := sha256.New()
	ctBuf := make([]byte, chunkSize+gcmTagSize)
	ptBuf := make([]byte, 0, chunkSize)

	var (
		frameHeader [frameHeaderSize]byte
		nonce       [nonceSize]byte
		aad         [aadSize]byte
		chunkIndex  uint32
	)
	copy(nonce[0:8], header[25:33])
	copy(aad[0:headerSize], header[:])

	for {
		if _, err := io.ReadFull(r, frameHeader[:]); err != nil {
			return headerKeyFP, plainBytes, "", fmt.Errorf(
				"truncated encrypted backup: missing final chunk (possible incomplete download or tampering): %w",
				err,
			)
		}

		isFinal := frameHeader[0]
		if isFinal != 0 && isFinal != 1 {
			return headerKeyFP, plainBytes, "", fmt.Errorf("invalid encrypted backup: bad final-chunk flag %d at chunk %d", isFinal, chunkIndex)
		}

		cipherLen := binary.BigEndian.Uint32(frameHeader[1:5])
		if cipherLen < gcmTagSize || uint64(cipherLen) > uint64(chunkSize)+uint64(gcmTagSize) {
			return headerKeyFP, plainBytes, "", fmt.Errorf(
				"invalid encrypted backup: out-of-range chunk length %d at chunk %d",
				cipherLen, chunkIndex,
			)
		}

		if _, err := io.ReadFull(r, ctBuf[:cipherLen]); err != nil {
			return headerKeyFP, plainBytes, "", fmt.Errorf("truncated encrypted backup while reading chunk %d: %w", chunkIndex, err)
		}

		binary.BigEndian.PutUint32(nonce[8:12], chunkIndex)
		binary.BigEndian.PutUint32(aad[headerSize:headerSize+4], chunkIndex)
		aad[headerSize+4] = isFinal

		pt, err := gcm.Open(ptBuf[:0], nonce[:], ctBuf[:cipherLen], aad[:])
		if err != nil {
			return headerKeyFP, plainBytes, "", fmt.Errorf(
				"encrypted backup authentication failed at chunk %d (data corrupted or tampered): %w",
				chunkIndex, err,
			)
		}
		ptBuf = pt

		if len(pt) > 0 {
			if _, err := w.Write(pt); err != nil {
				return headerKeyFP, plainBytes, "", fmt.Errorf("write decrypted output: %w", err)
			}
			_, _ = hasher.Write(pt)
			plainBytes += int64(len(pt))
		}

		if isFinal == 1 {
			var extra [1]byte
			n, terr := io.ReadFull(r, extra[:])
			if n > 0 {
				return headerKeyFP, plainBytes, "", errors.New("invalid encrypted backup: unexpected trailing data after final chunk")
			}
			if terr != io.EOF {
				return headerKeyFP, plainBytes, "", fmt.Errorf("verify end of encrypted backup: %w", terr)
			}
			return headerKeyFP, plainBytes, hex.EncodeToString(hasher.Sum(nil)), nil
		}

		if chunkIndex == math.MaxUint32 {
			return headerKeyFP, plainBytes, "", errors.New("encrypted backup exceeds maximum chunk index")
		}
		chunkIndex++
	}
}

// PeekEncryptedHeader validates the 33-byte backup container header and returns its key fingerprint.
func PeekEncryptedHeader(path string) (keyFingerprint string, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open encrypted backup: %w", err)
	}
	defer f.Close()

	var header [headerSize]byte
	_, fp, err := readAndValidateHeader(f, &header)
	if err != nil {
		return "", err
	}
	if !isLowerHex(fp) {
		return "", errors.New("invalid encrypted backup: malformed key fingerprint in header")
	}
	return fp, nil
}

func readAndValidateHeader(r io.Reader, header *[headerSize]byte) (chunkSize int, keyFP string, err error) {
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return 0, "", fmt.Errorf("invalid encrypted backup: truncated header: %w", err)
	}
	if string(header[0:8]) != FileMagic {
		return 0, "", errors.New("invalid encrypted backup: unrecognized file magic")
	}
	if header[8] != FileFormatVersion {
		return 0, "", fmt.Errorf("invalid encrypted backup: unsupported format version %d", header[8])
	}
	cs := binary.BigEndian.Uint32(header[9:13])
	if cs == 0 || cs > MaxChunkSize {
		return 0, "", fmt.Errorf("invalid encrypted backup: invalid chunk size %d", cs)
	}
	return int(cs), string(header[13:25]), nil
}

func isLowerHex(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}
