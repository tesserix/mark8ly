package media

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/mark8ly/marketplace-api/internal/s3scan"
)

// S3API is the part of *s3.Client the S3 store uses.
type S3API interface {
	HeadObject(ctx context.Context, in *s3.HeadObjectInput, opts ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
	CopyObject(ctx context.Context, in *s3.CopyObjectInput, opts ...func(*s3.Options)) (*s3.CopyObjectOutput, error)
	DeleteObject(ctx context.Context, in *s3.DeleteObjectInput, opts ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
}

// S3Presigner is the part of *s3.PresignClient the S3 store uses.
type S3Presigner interface {
	PresignPutObject(ctx context.Context, in *s3.PutObjectInput, opts ...func(*s3.PresignOptions)) (*v4.PresignedHTTPRequest, error)
	PresignGetObject(ctx context.Context, in *s3.GetObjectInput, opts ...func(*s3.PresignOptions)) (*v4.PresignedHTTPRequest, error)
}

// S3Uploader is the S3 counterpart of GCSUploader, with the same behaviour
// for missing keys, empty keys and cache headers.
type S3Uploader struct {
	client  S3API
	presign S3Presigner
	bucket  string
}

func NewS3Uploader(client S3API, presign S3Presigner, bucket string) *S3Uploader {
	return &S3Uploader{client: client, presign: presign, bucket: bucket}
}

func (u *S3Uploader) Verify(ctx context.Context, key string) (*Attrs, error) {
	out, err := s3scan.Read(ctx, func() (*s3.HeadObjectOutput, error) {
		return u.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(u.bucket), Key: aws.String(key)})
	})
	if err != nil {
		var nf *types.NotFound
		if errors.As(err, &nf) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("media: s3 head: %w", err)
	}
	return &Attrs{StorageKey: key, Size: aws.ToInt64(out.ContentLength), ContentType: aws.ToString(out.ContentType)}, nil
}

func (u *S3Uploader) SignedUploadURL(ctx context.Context, key, contentType string, expires time.Duration) (string, time.Time, error) {
	expiresAt := time.Now().Add(expires)
	req, err := u.presign.PresignPutObject(ctx,
		&s3.PutObjectInput{Bucket: aws.String(u.bucket), Key: aws.String(key), ContentType: aws.String(contentType)},
		s3.WithPresignExpires(expires))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("media: s3 presign put: %w", err)
	}
	return req.URL, expiresAt, nil
}

func (u *S3Uploader) SignedReadURL(ctx context.Context, key string, expires time.Duration) (string, time.Time, error) {
	expiresAt := time.Now().Add(expires)
	req, err := u.presign.PresignGetObject(ctx,
		&s3.GetObjectInput{Bucket: aws.String(u.bucket), Key: aws.String(key)},
		s3.WithPresignExpires(expires))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("media: s3 presign get: %w", err)
	}
	return req.URL, expiresAt, nil
}

// SetCacheControl rewrites the object's metadata in place. S3 replaces all
// metadata on a REPLACE copy, so the existing Content-Type is carried over.
func (u *S3Uploader) SetCacheControl(ctx context.Context, key, value string) error {
	head, err := u.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(u.bucket), Key: aws.String(key)})
	if err != nil {
		return fmt.Errorf("media: set cache-control on %s: %w", key, err)
	}
	_, err = u.client.CopyObject(ctx, &s3.CopyObjectInput{
		Bucket:            aws.String(u.bucket),
		Key:               aws.String(key),
		CopySource:        aws.String(u.bucket + "/" + key),
		MetadataDirective: types.MetadataDirectiveReplace,
		TaggingDirective:  types.TaggingDirectiveReplace, // Each version needs its own scan.
		CacheControl:      aws.String(value),
		ContentType:       head.ContentType,
	})
	if err != nil {
		return fmt.Errorf("media: set cache-control on %s: %w", key, err)
	}
	return nil
}

// Delete removes one object; S3 already treats a missing key as success.
func (u *S3Uploader) Delete(ctx context.Context, storageKey string) error {
	if strings.TrimSpace(storageKey) == "" {
		return errors.New("media: refusing to delete an empty storage key")
	}
	if _, err := u.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(u.bucket), Key: aws.String(storageKey)}); err != nil {
		return fmt.Errorf("media: delete object: %w", err)
	}
	return nil
}

func (u *S3Uploader) BucketName() string { return u.bucket }

var (
	_ Uploader               = (*S3Uploader)(nil)
	_ SignedURLGenerator     = (*S3Uploader)(nil)
	_ SignedReadURLGenerator = (*S3Uploader)(nil)
	_ MetadataSetter         = (*S3Uploader)(nil)
	_ Deleter                = (*S3Uploader)(nil)
)
