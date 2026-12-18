package emailevents

import (
	"context"
	"log/slog"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
)

// SQSAPI is the part of the SQS client QueueWorker uses.
type SQSAPI interface {
	ReceiveMessage(ctx context.Context, in *sqs.ReceiveMessageInput, optFns ...func(*sqs.Options)) (*sqs.ReceiveMessageOutput, error)
	DeleteMessage(ctx context.Context, in *sqs.DeleteMessageInput, optFns ...func(*sqs.Options)) (*sqs.DeleteMessageOutput, error)
}

// QueueWorker drains SES bounce and complaint events (SES → SNS → SQS) into
// email_sends through the same Applier as the Resend webhook.
type QueueWorker struct {
	sqs      SQSAPI
	queueURL string
	apply    func(context.Context, Event) error
	log      *slog.Logger
}

// NewQueueWorker builds a worker; apply is normally (*Applier).Apply.
func NewQueueWorker(client SQSAPI, queueURL string, apply func(context.Context, Event) error, log *slog.Logger) *QueueWorker {
	return &QueueWorker{sqs: client, queueURL: queueURL, apply: apply, log: log}
}

// Run long-polls until ctx is cancelled. A failed receive waits before the
// next try so an outage or missing permission does not spin.
func (w *QueueWorker) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := w.Poll(ctx); err != nil && ctx.Err() == nil {
			w.log.Error("emailevents: receive from SES events queue failed", "err", err)
			select {
			case <-ctx.Done():
			case <-time.After(10 * time.Second):
			}
		}
	}
}

// Poll receives one batch and handles each message. A message is deleted once
// applied, or when it is deliberately ignored or can never be read (logged, so
// it cannot loop). One whose apply failed stays for redelivery and, after the
// queue's receive limit, goes to the dead-letter queue.
func (w *QueueWorker) Poll(ctx context.Context) error {
	out, err := w.sqs.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
		QueueUrl:            aws.String(w.queueURL),
		MaxNumberOfMessages: 10,
		WaitTimeSeconds:     20,
	})
	if err != nil {
		return err
	}
	for _, m := range out.Messages {
		if w.handle(ctx, m) {
			if _, err := w.sqs.DeleteMessage(ctx, &sqs.DeleteMessageInput{
				QueueUrl:      aws.String(w.queueURL),
				ReceiptHandle: m.ReceiptHandle,
			}); err != nil {
				w.log.Warn("emailevents: delete from SES events queue failed", "message_id", aws.ToString(m.MessageId), "err", err)
			}
		}
	}
	return nil
}

// handle reports whether the message is finished with and may be deleted.
func (w *QueueWorker) handle(ctx context.Context, m types.Message) bool {
	ev, ok, err := ParseSESEvent([]byte(aws.ToString(m.Body)))
	if err != nil {
		// The body may hold recipient addresses, so only the id is logged.
		w.log.Warn("emailevents: unreadable SES event; dropping", "message_id", aws.ToString(m.MessageId), "err", err)
		return true
	}
	if !ok {
		return true
	}
	if err := w.apply(ctx, ev); err != nil {
		w.log.Error("emailevents: apply SES event failed", "event_id", ev.EventID, "err", err)
		return false
	}
	return true
}
