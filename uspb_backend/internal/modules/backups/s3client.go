package backups

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	s3ServiceName        = "s3"
	s3EmptyPayloadHash   = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	s3DefaultContentType = "application/octet-stream"
	s3ConnectTimeout     = 15 * time.Second
	s3RequestTimeout     = 10 * time.Minute
	s3HeaderTimeout      = 60 * time.Second
	s3MaxErrorBodyBytes  = 4096
)

// OffsiteStore defines the strictly append-only off-site backup storage interface.
// DeleteObject is intentionally omitted so application credentials never delete off-site copies.
type OffsiteStore interface {
	PutObject(ctx context.Context, key, contentType string, body io.ReadSeeker, size int64) error
	GetObject(ctx context.Context, key string, dst io.Writer) error
	HeadObject(ctx context.Context, key string) (size int64, exists bool, err error)
	EndpointHost() string
	Bucket() string
	Prefix() string
}

// S3Client is a pure-stdlib, path-style, append-only S3 SigV4 client compatible with
// Cloudflare R2, Backblaze B2, MinIO, and AWS S3.
type S3Client struct {
	endpointURL *url.URL
	region      string
	bucket      string
	accessKey   string
	secretKey   string
	prefix      string
	httpClient  *http.Client
	nowFn       func() time.Time
}

var _ OffsiteStore = (*S3Client)(nil)

// NewS3Client constructs an append-only S3-compatible SigV4 client using path-style URLs.
func NewS3Client(endpoint, region, bucket, accessKey, secretKey, prefix string) (*S3Client, error) {
	endpoint = strings.TrimSpace(endpoint)
	region = strings.TrimSpace(region)
	bucket = strings.TrimSpace(bucket)
	accessKey = strings.TrimSpace(accessKey)
	secretKey = strings.TrimSpace(secretKey)

	if endpoint == "" {
		return nil, errors.New("S3 endpoint must not be empty")
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("invalid S3 endpoint URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("unsupported S3 endpoint scheme %q (expected http or https)", u.Scheme)
	}
	if u.Host == "" {
		return nil, errors.New("S3 endpoint URL must include a host")
	}
	if u.User != nil {
		return nil, errors.New("S3 endpoint URL must not include embedded credentials")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("S3 endpoint URL must not include query parameters or fragments")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""

	if region == "" {
		region = "auto"
	}
	if bucket == "" {
		return nil, errors.New("S3 bucket must not be empty")
	}
	if strings.ContainsAny(bucket, `/\ 	`+"\x00") || strings.Contains(bucket, "..") {
		return nil, fmt.Errorf("invalid S3 bucket name %q", bucket)
	}
	if accessKey == "" || secretKey == "" {
		return nil, errors.New("S3 access key and secret key must not be empty")
	}

	normPrefix, err := normalizeS3Prefix(prefix)
	if err != nil {
		return nil, err
	}

	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   s3ConnectTimeout,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   s3ConnectTimeout,
		ResponseHeaderTimeout: s3HeaderTimeout,
		IdleConnTimeout:       90 * time.Second,
		MaxIdleConns:          10,
		MaxIdleConnsPerHost:   10,
	}

	httpClient := &http.Client{
		Transport: transport,
		Timeout:   s3RequestTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	return &S3Client{
		endpointURL: u,
		region:      region,
		bucket:      bucket,
		accessKey:   accessKey,
		secretKey:   secretKey,
		prefix:      normPrefix,
		httpClient:  httpClient,
		nowFn:       time.Now,
	}, nil
}

// EndpointHost returns the configured S3 endpoint host (including port when present).
func (c *S3Client) EndpointHost() string {
	return c.endpointURL.Host
}

// Bucket returns the configured S3 bucket name.
func (c *S3Client) Bucket() string {
	return c.bucket
}

// Prefix returns the normalized S3 object key prefix (empty or ending with '/').
func (c *S3Client) Prefix() string {
	return c.prefix
}

// PutObject streams body to the S3-compatible store using HTTP PUT and SigV4 signing.
// It hashes body in a streaming pass, verifies size, rewinds to offset 0, and uploads.
func (c *S3Client) PutObject(ctx context.Context, key, contentType string, body io.ReadSeeker, size int64) error {
	objectKey, err := c.resolveObjectKey(key)
	if err != nil {
		return err
	}
	if body == nil {
		return errors.New("S3 upload body must not be nil")
	}
	if size < 0 {
		return errors.New("S3 upload size must be non-negative")
	}

	if _, err := body.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("seek S3 upload body to start: %w", err)
	}
	hasher := sha256.New()
	actualSize, err := io.Copy(hasher, body)
	if err != nil {
		return fmt.Errorf("hash S3 upload body: %w", err)
	}
	if actualSize != size {
		return fmt.Errorf("S3 upload body size mismatch: read %d bytes, expected %d", actualSize, size)
	}
	if _, err := body.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("rewind S3 upload body before upload: %w", err)
	}
	payloadHash := hex.EncodeToString(hasher.Sum(nil))

	var bodyReader io.ReadCloser = http.NoBody
	if size > 0 {
		bodyReader = io.NopCloser(body)
	}

	req, err := c.newSignedRequest(ctx, http.MethodPut, objectKey, bodyReader, size, contentType, payloadHash)
	if err != nil {
		return err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("S3 PUT %q failed: %w", objectKey, err)
	}
	defer drainAndCloseBody(resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return c.statusError(http.MethodPut, objectKey, resp)
	}
	return nil
}

// GetObject downloads an object from the S3-compatible store into dst.
func (c *S3Client) GetObject(ctx context.Context, key string, dst io.Writer) error {
	objectKey, err := c.resolveObjectKey(key)
	if err != nil {
		return err
	}
	if dst == nil {
		return errors.New("S3 download writer must not be nil")
	}

	req, err := c.newSignedRequest(ctx, http.MethodGet, objectKey, nil, 0, "", s3EmptyPayloadHash)
	if err != nil {
		return err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("S3 GET %q failed: %w", objectKey, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		err := c.statusError(http.MethodGet, objectKey, resp)
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
		return err
	}

	if _, err := io.Copy(dst, resp.Body); err != nil {
		return fmt.Errorf("stream S3 GET %q response: %w", objectKey, err)
	}
	return nil
}

// HeadObject checks whether key exists in the S3-compatible store and returns its size.
// A 404 response returns (0, false, nil).
func (c *S3Client) HeadObject(ctx context.Context, key string) (size int64, exists bool, err error) {
	objectKey, err := c.resolveObjectKey(key)
	if err != nil {
		return 0, false, err
	}

	req, err := c.newSignedRequest(ctx, http.MethodHead, objectKey, nil, 0, "", s3EmptyPayloadHash)
	if err != nil {
		return 0, false, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, false, fmt.Errorf("S3 HEAD %q failed: %w", objectKey, err)
	}
	defer drainAndCloseBody(resp.Body)

	if resp.StatusCode == http.StatusNotFound {
		return 0, false, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, false, c.statusError(http.MethodHead, objectKey, resp)
	}

	if cl := strings.TrimSpace(resp.Header.Get("Content-Length")); cl != "" {
		parsed, err := strconv.ParseInt(cl, 10, 64)
		if err == nil && parsed >= 0 {
			return parsed, true, nil
		}
	}
	if resp.ContentLength >= 0 {
		return resp.ContentLength, true, nil
	}
	return 0, true, nil
}

func (c *S3Client) newSignedRequest(ctx context.Context, method, objectKey string, body io.Reader, contentLength int64, contentType, payloadHash string) (*http.Request, error) {
	decodedPath, canonicalURI := c.objectPaths(objectKey)
	targetURL := &url.URL{
		Scheme:  c.endpointURL.Scheme,
		Host:    c.endpointURL.Host,
		Path:    decodedPath,
		RawPath: canonicalURI,
	}

	req, err := http.NewRequestWithContext(ctx, method, targetURL.String(), body)
	if err != nil {
		return nil, fmt.Errorf("build S3 %s request: %w", method, err)
	}
	req.URL = targetURL
	req.Host = targetURL.Host
	if method == http.MethodPut {
		req.ContentLength = contentLength
		ct := strings.TrimSpace(contentType)
		if ct == "" {
			ct = s3DefaultContentType
		}
		req.Header.Set("Content-Type", ct)
	}

	c.signRequest(req, canonicalURI, payloadHash, c.nowFn().UTC())
	return req, nil
}

func (c *S3Client) objectPaths(objectKey string) (decodedPath string, canonicalURI string) {
	base := strings.Trim(c.endpointURL.Path, "/")
	var segments []string
	if base != "" {
		segments = append(segments, strings.Split(base, "/")...)
	}
	segments = append(segments, c.bucket)
	segments = append(segments, strings.Split(objectKey, "/")...)

	encoded := make([]string, len(segments))
	for i, seg := range segments {
		encoded[i] = awsEncodeSegment(seg)
	}
	return "/" + strings.Join(segments, "/"), "/" + strings.Join(encoded, "/")
}

func (c *S3Client) signRequest(req *http.Request, canonicalURI, payloadHash string, now time.Time) {
	amzDate := now.UTC().Format("20060102T150405Z")
	dateStamp := now.UTC().Format("20060102")

	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)

	headers := map[string]string{
		"host":                 req.Host,
		"x-amz-content-sha256": payloadHash,
		"x-amz-date":           amzDate,
	}
	if ct := strings.TrimSpace(req.Header.Get("Content-Type")); ct != "" {
		headers["content-type"] = ct
	}

	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	sort.Strings(names)

	var canonHeaders strings.Builder
	for _, name := range names {
		canonHeaders.WriteString(name)
		canonHeaders.WriteByte(':')
		canonHeaders.WriteString(strings.TrimSpace(headers[name]))
		canonHeaders.WriteByte('\n')
	}
	signedHeaders := strings.Join(names, ";")

	canonicalQuery := canonicalQueryString(req.URL.Query())
	canonicalRequest := strings.Join([]string{
		req.Method,
		canonicalURI,
		canonicalQuery,
		canonHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	scope := dateStamp + "/" + c.region + "/" + s3ServiceName + "/aws4_request"
	canonHash := s3SHA256Hex([]byte(canonicalRequest))
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		canonHash,
	}, "\n")

	signingKey := deriveSigningKey(c.secretKey, dateStamp, c.region, s3ServiceName)
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))

	authHeader := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		c.accessKey, scope, signedHeaders, signature)
	req.Header.Set("Authorization", authHeader)
}

func (c *S3Client) resolveObjectKey(key string) (string, error) {
	if err := validateS3ObjectKey(key); err != nil {
		return "", err
	}
	if c.prefix != "" && !strings.HasPrefix(key, c.prefix) {
		return c.prefix + key, nil
	}
	return key, nil
}

func normalizeS3Prefix(prefix string) (string, error) {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" || prefix == "/" {
		return "", nil
	}
	if strings.ContainsRune(prefix, '\\') || strings.ContainsRune(prefix, '\x00') || strings.Contains(prefix, "..") {
		return "", fmt.Errorf("invalid S3 prefix %q", prefix)
	}
	trimmed := strings.Trim(prefix, "/")
	if trimmed == "" {
		return "", nil
	}
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("invalid S3 prefix segment in %q", prefix)
		}
	}
	return trimmed + "/", nil
}

func validateS3ObjectKey(key string) error {
	if strings.TrimSpace(key) == "" {
		return errors.New("S3 object key must not be empty")
	}
	if strings.ContainsRune(key, '\x00') || strings.ContainsRune(key, '\\') || strings.Contains(key, "..") {
		return errors.New("invalid S3 object key: traversal or illegal characters are not allowed")
	}
	if strings.HasPrefix(key, "/") || strings.HasSuffix(key, "/") {
		return errors.New("invalid S3 object key: must not start or end with '/'")
	}
	for _, seg := range strings.Split(key, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return errors.New("invalid S3 object key: empty or dot path segments are not allowed")
		}
	}
	return nil
}

type s3ErrorXML struct {
	Code string `xml:"Code"`
}

func (c *S3Client) statusError(method, objectKey string, resp *http.Response) error {
	snippet, _ := io.ReadAll(io.LimitReader(resp.Body, s3MaxErrorBodyBytes))
	var parsed s3ErrorXML
	code := ""
	if xml.Unmarshal(snippet, &parsed) == nil {
		cand := strings.TrimSpace(parsed.Code)
		if cand != "" &&
			len(cand) <= 64 &&
			!strings.Contains(cand, c.accessKey) &&
			!strings.Contains(cand, c.secretKey) &&
			isSafeErrorCode(cand) {
			code = cand
		}
	}
	if code != "" {
		return fmt.Errorf("S3 %s %q returned HTTP %d (%s)", method, objectKey, resp.StatusCode, code)
	}
	return fmt.Errorf("S3 %s %q returned HTTP %d", method, objectKey, resp.StatusCode)
}

func isSafeErrorCode(s string) bool {
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if !((ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '-') {
			return false
		}
	}
	return true
}

func canonicalQueryString(q url.Values) string {
	if len(q) == 0 {
		return ""
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var parts []string
	for _, k := range keys {
		ek := awsEncodeSegment(k)
		vals := append([]string(nil), q[k]...)
		sort.Strings(vals)
		for _, v := range vals {
			parts = append(parts, ek+"="+awsEncodeSegment(v))
		}
	}
	return strings.Join(parts, "&")
}

// awsEncodeSegment encodes a string according to AWS SigV4 RFC 3986 rules:
// unreserved characters A-Z a-z 0-9 - _ . ~ remain literal; all other bytes become %XX.
func awsEncodeSegment(s string) string {
	const hexChars = "0123456789ABCDEF"
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if (ch >= 'A' && ch <= 'Z') ||
			(ch >= 'a' && ch <= 'z') ||
			(ch >= '0' && ch <= '9') ||
			ch == '-' || ch == '_' || ch == '.' || ch == '~' {
			b.WriteByte(ch)
		} else {
			b.WriteByte('%')
			b.WriteByte(hexChars[ch>>4])
			b.WriteByte(hexChars[ch&0x0F])
		}
	}
	return b.String()
}

func deriveSigningKey(secretKey, dateStamp, region, service string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secretKey), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, service)
	return hmacSHA256(kService, "aws4_request")
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(data))
	return mac.Sum(nil)
}

func s3SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func drainAndCloseBody(rc io.ReadCloser) {
	if rc == nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(rc, 64*1024))
	_ = rc.Close()
}
