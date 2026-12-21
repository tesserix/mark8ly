package csvjob

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
)

type memS3 struct {
	pending bool
	objects map[string][]byte
}

func (m *memS3) PutObject(_ context.Context, in *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	b, _ := io.ReadAll(in.Body)
	m.objects[aws.ToString(in.Bucket)+"/"+aws.ToString(in.Key)] = b
	return &s3.PutObjectOutput{}, nil
}

func (m *memS3) GetObject(_ context.Context, in *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	if m.pending {
		m.pending = false
		return nil, &smithy.GenericAPIError{Code: "AccessDenied"}
	}
	return &s3.GetObjectOutput{Body: io.NopCloser(bytes.NewReader(m.objects[aws.ToString(in.Bucket)+"/"+aws.ToString(in.Key)]))}, nil
}

func TestS3StoreRoundTrip(t *testing.T) {
	ctx := context.Background()
	fake := &memS3{objects: map[string][]byte{}}
	var s ObjectStore = NewS3Store(fake, "priv")

	if err := s.Upload(ctx, "csv-imports/s1/h.csv", strings.NewReader("title\nMug\n")); err != nil {
		t.Fatal(err)
	}
	fake.pending = true
	rc, err := s.Open(ctx, "csv-imports/s1/h.csv")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(rc)
	if string(got) != "title\nMug\n" {
		t.Fatalf("read back %q", got)
	}

	w, _ := s.New(ctx, "csv-imports/s1/h.csv.errors.csv")
	_ = w.WriteHeader([]string{"title"})
	_ = w.WriteRow([]string{"Mug"}, "price missing")
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if e := string(fake.objects["priv/csv-imports/s1/h.csv.errors.csv"]); !strings.Contains(e, "price missing") {
		t.Fatalf("error csv = %q", e)
	}
}
