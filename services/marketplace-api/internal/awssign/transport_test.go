package awssign

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
)

func TestRequestsAreSignedForLambdaWithoutABearer(t *testing.T) {
	var got *http.Request
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
	}))
	defer srv.Close()

	creds := aws.NewCredentialsCache(credentials.NewStaticCredentialsProvider("AKIDEXAMPLE", "secret", "session"))
	c := &http.Client{Transport: NewTransport(nil, creds, "ap-south-1")}

	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL+"/v1/x?mode=live", strings.NewReader(`{"a":1}`))
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	if _, err := c.Do(req); err != nil {
		t.Fatal(err)
	}

	auth := got.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/") || !strings.Contains(auth, "/ap-south-1/lambda/aws4_request") {
		t.Fatalf("Authorization = %q", auth)
	}
	if strings.Contains(strings.ToLower(auth), "x-forwarded-for") {
		t.Errorf("x-forwarded-for must not be signed: %q", auth)
	}
	if got.Header.Get("X-Forwarded-For") != "1.2.3.4" {
		t.Error("unsigned header was dropped")
	}
	if got.Header.Get("X-Amz-Content-Sha256") == "" || got.Header.Get("X-Amz-Security-Token") != "session" {
		t.Errorf("headers = %v", got.Header)
	}
	if gotBody != `{"a":1}` {
		t.Errorf("body = %q", gotBody)
	}
	if req.Header.Get("Authorization") != "" {
		t.Error("the caller's request was modified")
	}
}
