package csvjob

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/mark8ly/marketplace-api/internal/s3scan"
)

// ObjectStore is everything CSV import needs from object storage: Upload
// for the submit handler, Open for the worker, New for the error CSV.
type ObjectStore interface {
	Upload(ctx context.Context, path string, r io.Reader) error
	CSVReader
	ErrorWriterFactory
}

// S3API is the part of *s3.Client the S3 store uses.
type S3API interface {
	PutObject(ctx context.Context, in *s3.PutObjectInput, opts ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	GetObject(ctx context.Context, in *s3.GetObjectInput, opts ...func(*s3.Options)) (*s3.GetObjectOutput, error)
}

// S3Store is the S3 counterpart of GCSStore. On AWS it points at the
// private bucket: merchant product CSVs have no business behind the CDN.
type S3Store struct {
	client S3API
	bucket string
}

func NewS3Store(client S3API, bucket string) *S3Store {
	return &S3Store{client: client, bucket: bucket}
}

func (s *S3Store) Upload(ctx context.Context, path string, r io.Reader) error {
	// PutObject needs a seekable body for SigV4 payload signing; the CSV is
	// already capped in size by the handler, so buffering it is fine.
	body, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("csvjob: read %s: %w", path, err)
	}
	return s.put(ctx, path, body)
}

func (s *S3Store) Open(ctx context.Context, path string) (io.ReadCloser, error) {
	out, err := s3scan.Read(ctx, func() (*s3.GetObjectOutput, error) {
		return s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(path)})
	})
	if err != nil {
		return nil, fmt.Errorf("csvjob: open %s: %w", path, err)
	}
	return out.Body, nil
}

func (s *S3Store) New(ctx context.Context, path string) (ErrorCSVWriter, error) {
	return NewErrorCSVWriter(&s3Writer{ctx: ctx, store: s, path: path}), nil
}

func (s *S3Store) put(ctx context.Context, path string, body []byte) error {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(path),
		Body:        bytes.NewReader(body),
		ContentType: aws.String("text/csv"),
	})
	if err != nil {
		return fmt.Errorf("csvjob: upload %s: %w", path, err)
	}
	return nil
}

// s3Writer buffers the error CSV and writes it on Close (S3 has no
// streaming writer; error CSVs are bounded by MaxImportRows).
type s3Writer struct {
	ctx   context.Context
	store *S3Store
	path  string
	buf   bytes.Buffer
}

func (w *s3Writer) Write(p []byte) (int, error) { return w.buf.Write(p) }

func (w *s3Writer) Close() error { return w.store.put(w.ctx, w.path, w.buf.Bytes()) }
