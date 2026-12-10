package backups

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestS3Client_PutGetHeadOnly(t *testing.T) {
	t.Parallel()

	payload := []byte("encrypted-backup-payload-bytes-for-sigv4-test")
	payloadSum := sha256.Sum256(payload)
	wantPayloadSHA := hex.EncodeToString(payloadSum[:])
	emptySum := sha256.Sum256(nil)
	wantEmptySHA := hex.EncodeToString(emptySum[:])

	var (
		mu      sync.Mutex
		objects = make(map[string][]byte)
		ctypes  = make(map[string]string)
		methods []string
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		methods = append(methods, r.Method)
		mu.Unlock()

		if r.Method == http.MethodDelete {
			t.Errorf("unexpected DELETE request to %s; client must be strictly append-only", r.URL.Path)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 ") {
			t.Errorf("method %s: Authorization header %q does not start with AWS4-HMAC-SHA256", r.Method, auth)
		}
		if !strings.Contains(auth, "Credential=test-access-key/") || !strings.Contains(auth, "/auto/s3/aws4_request") {
			t.Errorf("method %s: unexpected credential scope in Authorization header: %q", r.Method, auth)
		}
		if r.Header.Get("X-Amz-Date") == "" {
			t.Errorf("method %s: missing X-Amz-Date header", r.Method)
		}

		gotHash := r.Header.Get("X-Amz-Content-Sha256")
		switch r.Method {
		case http.MethodPut:
			if gotHash != wantPayloadSHA {
				t.Errorf("PUT X-Amz-Content-Sha256 = %q, want %q", gotHash, wantPayloadSHA)
			}
			if !strings.Contains(auth, "SignedHeaders=content-type;host;x-amz-content-sha256;x-amz-date") {
				t.Errorf("PUT SignedHeaders missing expected sorted headers: %q", auth)
			}
			data, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("PUT read body: %v", err)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			mu.Lock()
			objects[r.URL.Path] = data
			ctypes[r.URL.Path] = r.Header.Get("Content-Type")
			mu.Unlock()
			w.WriteHeader(http.StatusOK)

		case http.MethodHead:
			if gotHash != wantEmptySHA {
				t.Errorf("HEAD X-Amz-Content-Sha256 = %q, want %q", gotHash, wantEmptySHA)
			}
			mu.Lock()
			data, ok := objects[r.URL.Path]
			ct := ctypes[r.URL.Path]
			mu.Unlock()
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", ct)
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
			w.WriteHeader(http.StatusOK)

		case http.MethodGet:
			if gotHash != wantEmptySHA {
				t.Errorf("GET X-Amz-Content-Sha256 = %q, want %q", gotHash, wantEmptySHA)
			}
			mu.Lock()
			data, ok := objects[r.URL.Path]
			ct := ctypes[r.URL.Path]
			mu.Unlock()
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", ct)
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)

		default:
			t.Errorf("unexpected HTTP method %s", r.Method)
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	client, err := NewS3Client(srv.URL, "auto", "uspb-bucket", "test-access-key", "test-secret-key", "uspb-backups/")
	if err != nil {
		t.Fatalf("NewS3Client() error = %v", err)
	}

	var _ OffsiteStore = client

	if got := client.Bucket(); got != "uspb-bucket" {
		t.Errorf("Bucket() = %q, want %q", got, "uspb-bucket")
	}
	if got := client.Prefix(); got != "uspb-backups/" {
		t.Errorf("Prefix() = %q, want %q", got, "uspb-backups/")
	}
	if got := client.EndpointHost(); got != strings.TrimPrefix(srv.URL, "http://") {
		t.Errorf("EndpointHost() = %q, want %q", got, strings.TrimPrefix(srv.URL, "http://"))
	}

	ctx := context.Background()
	key := "uspb-backup-20261210-120000-deadbeef.uspb.enc"
	wantPath := "/uspb-bucket/uspb-backups/" + key

	// Start reader at a non-zero offset to verify PutObject rewinds to 0 before hashing/uploading.
	reader := bytes.NewReader(payload)
	if _, err := reader.Seek(5, io.SeekStart); err != nil {
		t.Fatalf("seek reader: %v", err)
	}

	if err := client.PutObject(ctx, key, "application/octet-stream", reader, int64(len(payload))); err != nil {
		t.Fatalf("PutObject() error = %v", err)
	}

	size, exists, err := client.HeadObject(ctx, key)
	if err != nil {
		t.Fatalf("HeadObject() error = %v", err)
	}
	if !exists || size != int64(len(payload)) {
		t.Fatalf("HeadObject() = (%d, %v), want (%d, true)", size, exists, len(payload))
	}

	// HeadObject with already-prefixed key must not double-prefix.
	size2, exists2, err := client.HeadObject(ctx, "uspb-backups/"+key)
	if err != nil {
		t.Fatalf("HeadObject(prefixed) error = %v", err)
	}
	if !exists2 || size2 != int64(len(payload)) {
		t.Fatalf("HeadObject(prefixed) = (%d, %v), want (%d, true)", size2, exists2, len(payload))
	}

	var downloaded bytes.Buffer
	if err := client.GetObject(ctx, key, &downloaded); err != nil {
		t.Fatalf("GetObject() error = %v", err)
	}
	if !bytes.Equal(downloaded.Bytes(), payload) {
		t.Fatalf("GetObject() payload mismatch: got %d bytes, want %d bytes", downloaded.Len(), len(payload))
	}

	// Missing object returns exists=false, err=nil.
	missSize, missExists, err := client.HeadObject(ctx, "missing.uspb.enc")
	if err != nil || missExists || missSize != 0 {
		t.Fatalf("HeadObject(missing) = (%d, %v, %v), want (0, false, nil)", missSize, missExists, err)
	}

	mu.Lock()
	defer mu.Unlock()
	if _, ok := objects[wantPath]; !ok {
		t.Errorf("expected stored object at path %q", wantPath)
	}
	for _, m := range methods {
		if m != http.MethodPut && m != http.MethodHead && m != http.MethodGet {
			t.Errorf("disallowed HTTP method observed: %s", m)
		}
	}
}

func TestS3Client_NetworkFailureReturnsError(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	endpoint := srv.URL
	srv.Close()

	client, err := NewS3Client(endpoint, "auto", "uspb-bucket", "ak", "sk", "prefix/")
	if err != nil {
		t.Fatalf("NewS3Client() error = %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	start := time.Now()
	_, _, err = client.HeadObject(ctx, "test.uspb.enc")
	if err == nil {
		t.Fatal("HeadObject() on closed server succeeded, want error")
	}
	if elapsed := time.Since(start); elapsed > 6*time.Second {
		t.Fatalf("HeadObject() hung for %v", elapsed)
	}

	start = time.Now()
	if err := client.PutObject(ctx, "test.uspb.enc", "application/octet-stream", bytes.NewReader([]byte("x")), 1); err == nil {
		t.Fatal("PutObject() on closed server succeeded, want error")
	}
	if elapsed := time.Since(start); elapsed > 6*time.Second {
		t.Fatalf("PutObject() hung for %v", elapsed)
	}
}

func TestS3Client_RejectsInvalidKeysAndDoesNotLeakSecrets(t *testing.T) {
	t.Parallel()

	const (
		accessKey = "SUPERSECRETACCESSKEY123"
		secretKey = "SUPERSECRETSECRETKEY456"
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`<Error><Code>AccessDenied</Code><Message>denied ` + secretKey + ` ` + accessKey + `</Message></Error>`))
	}))
	defer srv.Close()

	client, err := NewS3Client(srv.URL, "us-east-1", "bucket", accessKey, secretKey, "backups")
	if err != nil {
		t.Fatalf("NewS3Client() error = %v", err)
	}
	if client.Prefix() != "backups/" {
		t.Errorf("Prefix() = %q, want %q", client.Prefix(), "backups/")
	}

	badKeys := []string{"", " ", "../escape.enc", "a/../b.enc", "/leading.enc", `back\slash.enc`, "dir/", "bad\x00key"}
	for _, k := range badKeys {
		if _, _, err := client.HeadObject(context.Background(), k); err == nil {
			t.Errorf("HeadObject(%q) succeeded, want error", k)
		}
		if err := client.PutObject(context.Background(), k, "application/octet-stream", bytes.NewReader([]byte("a")), 1); err == nil {
			t.Errorf("PutObject(%q) succeeded, want error", k)
		}
		var buf bytes.Buffer
		if err := client.GetObject(context.Background(), k, &buf); err == nil {
			t.Errorf("GetObject(%q) succeeded, want error", k)
		}
	}

	err = client.PutObject(context.Background(), "valid.enc", "application/octet-stream", bytes.NewReader([]byte("a")), 1)
	if err == nil {
		t.Fatal("PutObject() on 403 response succeeded, want error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "403") {
		t.Errorf("error %q should include HTTP status code 403", msg)
	}
	if strings.Contains(msg, accessKey) || strings.Contains(msg, secretKey) {
		t.Errorf("error message leaked credentials: %q", msg)
	}
}

func TestS3Client_EncodesSpecialPathSegments(t *testing.T) {
	t.Parallel()

	var gotRawURI string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRawURI = r.URL.EscapedPath()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client, err := NewS3Client(srv.URL, "auto", "my-bucket", "ak", "sk", "sub dir/")
	if err != nil {
		t.Fatalf("NewS3Client() error = %v", err)
	}
	if err := client.PutObject(context.Background(), "backup file+1.enc", "application/octet-stream", bytes.NewReader([]byte("ok")), 2); err != nil {
		t.Fatalf("PutObject() error = %v", err)
	}
	want := "/my-bucket/sub%20dir/backup%20file%2B1.enc"
	if gotRawURI != want {
		t.Fatalf("request EscapedPath = %q, want %q", gotRawURI, want)
	}
}
