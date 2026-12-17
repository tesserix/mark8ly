package emailevents

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
)

type fakeSQS struct {
	mu       sync.Mutex
	batches  [][]types.Message
	receives []*sqs.ReceiveMessageInput
	deleted  []string
	recvErr  error
}

func (f *fakeSQS) ReceiveMessage(ctx context.Context, in *sqs.ReceiveMessageInput, _ ...func(*sqs.Options)) (*sqs.ReceiveMessageOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.receives = append(f.receives, in)
	if f.recvErr != nil {
		return nil, f.recvErr
	}
	if len(f.batches) == 0 {
		return &sqs.ReceiveMessageOutput{}, nil
	}
	b := f.batches[0]
	f.batches = f.batches[1:]
	return &sqs.ReceiveMessageOutput{Messages: b}, nil
}

func (f *fakeSQS) DeleteMessage(ctx context.Context, in *sqs.DeleteMessageInput, _ ...func(*sqs.Options)) (*sqs.DeleteMessageOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, aws.ToString(in.ReceiptHandle))
	return &sqs.DeleteMessageOutput{}, nil
}

func msg(receipt string, body []byte) types.Message {
	return types.Message{ReceiptHandle: aws.String(receipt), Body: aws.String(string(body))}
}

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestQueueWorker_Poll(t *testing.T) {
	transient := `{"eventType":"Bounce","bounce":{"bounceType":"Transient"},"mail":{"tags":{"send_id":["` + testSendID + `"]}}}`
	q := &fakeSQS{batches: [][]types.Message{{
		msg("r-applied", snsEnvelope(t, "sns-1", sesPermanentBounce)),
		msg("r-malformed", []byte("{")),
		msg("r-ignored", snsEnvelope(t, "sns-2", transient)),
	}}}
	var applied []Event
	w := NewQueueWorker(q, "https://sqs.example/queue", func(_ context.Context, ev Event) error {
		applied = append(applied, ev)
		return nil
	}, quietLog())

	if err := w.Poll(context.Background()); err != nil {
		t.Fatalf("Poll: %v", err)
	}
	if len(applied) != 1 || applied[0].EventID != "sns-1" || applied[0].Type != "email.bounced" {
		t.Fatalf("applied = %+v, want the one permanent bounce", applied)
	}
	want := []string{"r-applied", "r-malformed", "r-ignored"}
	if len(q.deleted) != len(want) {
		t.Fatalf("deleted = %v, want %v", q.deleted, want)
	}
	for i := range want {
		if q.deleted[i] != want[i] {
			t.Fatalf("deleted = %v, want %v", q.deleted, want)
		}
	}
	in := q.receives[0]
	if aws.ToString(in.QueueUrl) != "https://sqs.example/queue" || in.MaxNumberOfMessages != 10 || in.WaitTimeSeconds != 20 {
		t.Fatalf("receive input = %+v, want bounded long poll on the queue", in)
	}
}

func TestQueueWorker_ApplyFailureKeepsMessage(t *testing.T) {
	q := &fakeSQS{batches: [][]types.Message{{msg("r-1", snsEnvelope(t, "sns-1", sesPermanentBounce))}}}
	w := NewQueueWorker(q, "u", func(context.Context, Event) error { return errors.New("db down") }, quietLog())
	if err := w.Poll(context.Background()); err != nil {
		t.Fatalf("Poll: %v", err)
	}
	if len(q.deleted) != 0 {
		t.Fatalf("deleted = %v; a failed apply must stay on the queue for redelivery", q.deleted)
	}
}

func TestQueueWorker_RunStopsOnCancel(t *testing.T) {
	q := &fakeSQS{recvErr: errors.New("throttled")}
	w := NewQueueWorker(q, "u", func(context.Context, Event) error { return nil }, quietLog())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
}
