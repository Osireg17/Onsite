// Package storage is a minimal client for the project's Railway Bucket (an
// S3-compatible object store), scoped to generator's one use case: upload a
// generated problem's file bytes, and delete them again if the surrounding
// write has to roll back. It is not a general-purpose S3 SDK wrapper.
package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"go.uber.org/zap"
)

// Client is a thin wrapper around an S3-compatible client, bound to one
// bucket for the lifetime of the Client.
type Client struct {
	s3     *s3.Client
	bucket string
}

// NewClient builds a Client against an S3-compatible endpoint (Railway
// Buckets). All parameters are required; endpoint and region come from the
// bucket's connection details, not AWS's own region list, since this is not
// necessarily talking to AWS itself.
func NewClient(ctx context.Context, endpoint, region, bucket, accessKeyID, secretAccessKey string) (*Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(accessKeyID, secretAccessKey, "")),
	)
	if err != nil {
		return nil, fmt.Errorf("storage: loading config: %w", err)
	}

	s3Client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(endpoint)
		o.UsePathStyle = true
	})

	return &Client{s3: s3Client, bucket: bucket}, nil
}

// Upload writes content to key, overwriting any existing object at that key.
func (c *Client) Upload(ctx context.Context, key string, content []byte) error {
	return c.UploadWithContentType(ctx, key, content, "")
}

// UploadWithContentType is Upload plus a stored Content-Type. An empty
// contentType leaves it unset.
func (c *Client) UploadWithContentType(ctx context.Context, key string, content []byte, contentType string) error {
	input := &s3.PutObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
		Body:   bytes.NewReader(content),
	}
	if contentType != "" {
		input.ContentType = aws.String(contentType)
	}
	if _, err := c.s3.PutObject(ctx, input); err != nil {
		return fmt.Errorf("storage: uploading %q: %w", key, err)
	}
	return nil
}

// maxObjectBytes is the largest object GetObject will read into memory.
// Problem files are code — 1 MiB per file is already very generous.
const maxObjectBytes = 1 << 20 // 1 MiB

// GetObject fetches the bytes stored at key from the bucket. It returns an
// error if the object exceeds maxObjectBytes, so callers cannot inadvertently
// exhaust server memory on a large or malformed object.
func (c *Client) GetObject(ctx context.Context, key string) ([]byte, error) {
	out, err := c.s3.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, fmt.Errorf("storage: getting %q: %w", key, err)
	}
	defer func() { _ = out.Body.Close() }()
	// Read one byte past the limit so we can detect an oversize object
	// without reading the whole thing into memory first.
	data, err := io.ReadAll(io.LimitReader(out.Body, maxObjectBytes+1))
	if err != nil {
		return nil, fmt.Errorf("storage: reading %q: %w", key, err)
	}
	if int64(len(data)) > maxObjectBytes {
		return nil, fmt.Errorf("storage: object %q exceeds maximum size (%d bytes)", key, maxObjectBytes)
	}
	return data, nil
}

// Delete removes every object in keys, on a best-effort basis: it does not
// stop at the first failure, it attempts every key. Callers use Delete to
// roll back a partially-completed upload, so a stuck object at key 2
// shouldn't prevent cleanup of keys 3 through N. Each failure is logged as
// it happens — Delete is typically called from a failure path that's about
// to give up and return an error of its own, and a caller only propagating
// Delete's error risks that error being swallowed alongside it. Delete also
// returns a single error joining every failure, for callers that want to
// act on it directly.
func (c *Client) Delete(ctx context.Context, keys []string) error {
	var errs []error
	for _, key := range keys {
		_, err := c.s3.DeleteObject(ctx, &s3.DeleteObjectInput{
			Bucket: aws.String(c.bucket),
			Key:    aws.String(key),
		})
		if err != nil {
			wrapped := fmt.Errorf("deleting %q: %w", key, err)
			zap.L().Warn("storage: failed to delete object during rollback", zap.String("key", key), zap.Error(err))
			errs = append(errs, wrapped)
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("storage: %w", errors.Join(errs...))
	}
	return nil
}
