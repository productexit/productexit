package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const emptyPayload = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// s3 is a small S3-compatible client: put, get and delete one object.
type s3 struct {
	endpoint  string
	region    string
	bucket    string
	accessKey string
	secretKey string
	pathStyle bool
	client    *http.Client
	now       func() time.Time
}

func newS3(settings Settings) (*s3, error) {
	if settings == nil {
		return nil, errors.New("storage: S3 settings are missing")
	}
	region := strings.TrimSpace(settings.Get(KeyRegion))
	if region == "" {
		region = "us-east-1"
	}
	endpoint := strings.TrimRight(strings.TrimSpace(settings.Get(KeyEndpoint)), "/")
	pathStyle := false
	if endpoint == "" {
		endpoint = "https://s3." + region + ".amazonaws.com"
	} else {
		pathStyle = true
	}
	switch strings.ToLower(strings.TrimSpace(settings.Get(KeyPathStyle))) {
	case "true", "1", "yes":
		pathStyle = true
	case "false", "0", "no":
		pathStyle = false
	}
	bucket := strings.TrimSpace(settings.Get(KeyBucket))
	access := strings.TrimSpace(settings.Get(KeyAccessKey))
	secret := settings.Get(KeySecretKey)
	if bucket == "" || access == "" || secret == "" {
		return nil, errors.New("storage: set S3_BUCKET, S3_ACCESS_KEY_ID and S3_SECRET_ACCESS_KEY")
	}
	return &s3{
		endpoint: endpoint, region: region, bucket: bucket,
		accessKey: access, secretKey: secret, pathStyle: pathStyle,
		client: &http.Client{Timeout: 2 * time.Minute},
		now:    time.Now,
	}, nil
}

func (c *s3) objectURL(key string) (string, error) {
	escaped := escapeKey(key)
	base, err := url.Parse(c.endpoint)
	if err != nil || base.Host == "" || (base.Scheme != "https" && base.Scheme != "http") {
		return "", errors.New("storage: S3 endpoint must be a full URL")
	}
	if c.pathStyle {
		base.Path = strings.TrimRight(base.Path, "/") + "/" + c.bucket + "/" + escaped
		return base.String(), nil
	}
	base.Host = c.bucket + "." + base.Host
	base.Path = "/" + escaped
	return base.String(), nil
}

func escapeKey(key string) string {
	parts := strings.Split(key, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

func (c *s3) Put(ctx context.Context, key string, body []byte, contentType string) error {
	return c.do(ctx, http.MethodPut, key, body, contentType)
}

func (c *s3) Get(ctx context.Context, key string) ([]byte, error) {
	u, err := c.objectURL(key)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	c.sign(req, emptyPayload)
	res, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	buf, err := io.ReadAll(io.LimitReader(res.Body, 50<<20+1))
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("storage: S3 get %s", res.Status)
	}
	return buf, nil
}

func (c *s3) Delete(ctx context.Context, key string) error {
	return c.do(ctx, http.MethodDelete, key, nil, "")
}

func (c *s3) do(ctx context.Context, method, key string, body []byte, contentType string) error {
	u, err := c.objectURL(key)
	if err != nil {
		return err
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, reader)
	if err != nil {
		return err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	sum := sha256.Sum256(body)
	c.sign(req, hex.EncodeToString(sum[:]))
	res, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, res.Body)
	if method == http.MethodDelete && (res.StatusCode == http.StatusNoContent || res.StatusCode == http.StatusNotFound) {
		return nil
	}
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("storage: S3 %s %s", method, res.Status)
	}
	return nil
}

func (c *s3) sign(req *http.Request, payloadHash string) {
	now := c.now().UTC()
	amzDate := now.Format("20060102T150405Z")
	date := now.Format("20060102")
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payloadHash)
	host := req.URL.Host
	canonicalHeaders := "host:" + host + "\n" + "x-amz-content-sha256:" + payloadHash + "\n" + "x-amz-date:" + amzDate + "\n"
	signed := "host;x-amz-content-sha256;x-amz-date"
	if ct := req.Header.Get("Content-Type"); ct != "" {
		canonicalHeaders = "content-type:" + ct + "\n" + canonicalHeaders
		signed = "content-type;" + signed
	}
	canonical := strings.Join([]string{
		req.Method,
		req.URL.EscapedPath(),
		req.URL.RawQuery,
		canonicalHeaders,
		signed,
		payloadHash,
	}, "\n")
	scope := date + "/" + c.region + "/s3/aws4_request"
	sum := sha256.Sum256([]byte(canonical))
	stringToSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + hex.EncodeToString(sum[:])
	key := deriveSigningKey(c.secretKey, date, c.region, "s3")
	sig := hex.EncodeToString(hmacSHA256(key, stringToSign))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+c.accessKey+"/"+scope+
		", SignedHeaders="+signed+", Signature="+sig)
}

func deriveSigningKey(secret, date, region, service string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secret), date)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, service)
	return hmacSHA256(kService, "aws4_request")
}

func hmacSHA256(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	_, _ = m.Write([]byte(data))
	return m.Sum(nil)
}
