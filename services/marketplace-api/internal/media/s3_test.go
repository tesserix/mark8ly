package media

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
)

type fakeS3 struct {
	pending int
	objects map[string]*s3.HeadObjectOutput
	copied  *s3.CopyObjectInput
	deleted []string
}

func (f *fakeS3) HeadObject(_ context.Context, in *s3.HeadObjectInput, _ ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	if f.pending > 0 {
		f.pending--
		return nil, &smithy.GenericAPIError{Code: "Forbidden"}
	}
	if o, ok := f.objects[aws.ToString(in.Key)]; ok {
		return o, nil
	}
	return nil, &types.NotFound{}
}

func (f *fakeS3) CopyObject(_ context.Context, in *s3.CopyObjectInput, _ ...func(*s3.Options)) (*s3.CopyObjectOutput, error) {
	f.copied = in
	return &s3.CopyObjectOutput{}, nil
}

func (f *fakeS3) DeleteObject(_ context.Context, in *s3.DeleteObjectInput, _ ...func(*s3.Options)) (*s3.DeleteObjectOutput, error) {
	f.deleted = append(f.deleted, aws.ToString(in.Key)) // S3 deletes of missing keys succeed
	return &s3.DeleteObjectOutput{}, nil
}

type fakePresign struct {
	put     *s3.PutObjectInput
	expires time.Duration
}

func (f *fakePresign) PresignPutObject(_ context.Context, in *s3.PutObjectInput, opts ...func(*s3.PresignOptions)) (*v4.PresignedHTTPRequest, error) {
	f.put = in
	var o s3.PresignOptions
	for _, fn := range opts {
		fn(&o)
	}
	f.expires = o.Expires
	return &v4.PresignedHTTPRequest{URL: "https://bucket.s3/put"}, nil
}

func (f *fakePresign) PresignGetObject(_ context.Context, _ *s3.GetObjectInput, opts ...func(*s3.PresignOptions)) (*v4.PresignedHTTPRequest, error) {
	var o s3.PresignOptions
	for _, fn := range opts {
		fn(&o)
	}
	f.expires = o.Expires
	return &v4.PresignedHTTPRequest{URL: "https://bucket.s3/get"}, nil
}

func TestS3VerifyMissingIsErrNotFound(t *testing.T) {
	u := NewS3Uploader(&fakeS3{}, &fakePresign{}, "b")
	if _, err := u.Verify(context.Background(), "k"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestS3VerifyReturnsSizeAndType(t *testing.T) {
	f := &fakeS3{objects: map[string]*s3.HeadObjectOutput{
		"k": {ContentLength: aws.Int64(42), ContentType: aws.String("image/png")},
	}}
	a, err := NewS3Uploader(f, &fakePresign{}, "b").Verify(context.Background(), "k")
	if err != nil || a.Size != 42 || a.ContentType != "image/png" || a.StorageKey != "k" {
		t.Fatalf("got %+v, %v", a, err)
	}
}

func TestS3DeleteMissingIsNil(t *testing.T) {
	if err := NewS3Uploader(&fakeS3{}, &fakePresign{}, "b").Delete(context.Background(), "gone"); err != nil {
		t.Fatal(err)
	}
}

func TestS3DeleteEmptyKeyErrors(t *testing.T) {
	f := &fakeS3{}
	if err := NewS3Uploader(f, &fakePresign{}, "b").Delete(context.Background(), "  "); err == nil {
		t.Fatal("want error for empty key")
	}
	if len(f.deleted) != 0 {
		t.Fatalf("deleted %v", f.deleted)
	}
}

func TestS3SetCacheControlKeepsContentType(t *testing.T) {
	f := &fakeS3{objects: map[string]*s3.HeadObjectOutput{"k": {ContentType: aws.String("image/webp")}}}
	if err := NewS3Uploader(f, &fakePresign{}, "b").SetCacheControl(context.Background(), "k", "public, max-age=1"); err != nil {
		t.Fatal(err)
	}
	c := f.copied
	if c == nil || aws.ToString(c.CacheControl) != "public, max-age=1" || aws.ToString(c.ContentType) != "image/webp" ||
		c.TaggingDirective != types.TaggingDirectiveReplace || c.MetadataDirective != types.MetadataDirectiveReplace || aws.ToString(c.CopySource) != "b/k" {
		t.Fatalf("copy input %+v", c)
	}
}

func TestS3SignedUploadURLPassesContentTypeAndExpiry(t *testing.T) {
	p := &fakePresign{}
	url, exp, err := NewS3Uploader(&fakeS3{}, p, "b").SignedUploadURL(context.Background(), "k", "image/jpeg", 15*time.Minute)
	if err != nil || url != "https://bucket.s3/put" {
		t.Fatalf("%q %v", url, err)
	}
	if aws.ToString(p.put.ContentType) != "image/jpeg" || p.expires != 15*time.Minute {
		t.Fatalf("presign %+v %v", p.put, p.expires)
	}
	if d := time.Until(exp); d < 14*time.Minute || d > 15*time.Minute {
		t.Fatalf("expiresAt off by %v", d)
	}
}

func TestS3ImplementsMediaInterfaces(t *testing.T) {
	var u any = NewS3Uploader(&fakeS3{}, &fakePresign{}, "b")
	for name, ok := range map[string]bool{
		"Uploader":               is[Uploader](u),
		"SignedURLGenerator":     is[SignedURLGenerator](u),
		"SignedReadURLGenerator": is[SignedReadURLGenerator](u),
		"MetadataSetter":         is[MetadataSetter](u),
		"Deleter":                is[Deleter](u),
	} {
		if !ok {
			t.Errorf("S3Uploader does not implement %s", name)
		}
	}
}

func is[T any](v any) bool { _, ok := v.(T); return ok }

func TestVerifyWaitsForScanAndHonorsCancellation(t *testing.T) {
	f := &fakeS3{pending: 1, objects: map[string]*s3.HeadObjectOutput{"key": {ContentLength: aws.Int64(42)}}}
	u := NewS3Uploader(f, nil, "media")
	attrs, err := u.Verify(context.Background(), "key")
	if err != nil || attrs.Size != 42 {
		t.Fatalf("after scan: %v %v", attrs, err)
	}
	f.pending = 2
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = u.Verify(ctx, "key"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled: %v", err)
	}
}
