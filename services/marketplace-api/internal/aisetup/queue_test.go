package aisetup

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/sqs"
)

type fakeSQS struct{ in *sqs.SendMessageInput }

func (f *fakeSQS) SendMessage(_ context.Context, in *sqs.SendMessageInput, _ ...func(*sqs.Options)) (*sqs.SendMessageOutput, error) {
	f.in = in
	return &sqs.SendMessageOutput{}, nil
}

type recStages struct{ got []string }

func (r *recStages) Run(_ context.Context, stage, id string) error {
	r.got = append(r.got, stage+":"+id)
	if id == "bad" {
		return errors.New("boom")
	}
	return nil
}

func TestQueueJobsSendsStageAndRequest(t *testing.T) {
	f := &fakeSQS{}
	if err := (&QueueJobs{SQS: f, URL: "https://sqs.example/q"}).Enqueue(context.Background(), StageCreate, "r1"); err != nil {
		t.Fatal(err)
	}
	if *f.in.QueueUrl != "https://sqs.example/q" {
		t.Fatalf("queue url = %q", *f.in.QueueUrl)
	}
	var m jobMessage
	if err := json.Unmarshal([]byte(*f.in.MessageBody), &m); err != nil || m.Stage != StageCreate || m.RequestID != "r1" {
		t.Fatalf("body = %s (%v)", *f.in.MessageBody, err)
	}
}

func TestEventsRunsEachRecordAndAlwaysAcks(t *testing.T) {
	rs := &recStages{}
	h := EventsHandler(rs, slog.New(slog.NewTextHandler(io.Discard, nil)))
	body := `{"Records":[
		{"messageId":"a","body":"{\"stage\":\"read\",\"request_id\":\"r1\"}"},
		{"messageId":"b","body":"not json"},
		{"messageId":"c","body":"{\"stage\":\"create\",\"request_id\":\"bad\"}"}]}`
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(body)))
	// A stage error is already recorded on the run; redelivery could import products twice.
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if strings.Join(rs.got, ",") != "read:r1,create:bad" {
		t.Fatalf("ran %v", rs.got)
	}
}

func TestEventsRejectsNonSQSBody(t *testing.T) {
	w := httptest.NewRecorder()
	EventsHandler(&recStages{}, slog.New(slog.NewTextHandler(io.Discard, nil))).
		ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(`{}`)))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestGatewayClientFromSecret(t *testing.T) {
	id, secret, err := GatewayClient(`{"client_id":"cid","client_secret":"cs"}`)
	if err != nil || id != "cid" || secret != "cs" {
		t.Fatalf("got %q %q %v", id, secret, err)
	}
	if _, _, err := GatewayClient(`{"client_id":"cid"}`); err == nil {
		t.Fatal("missing secret accepted")
	}
}
