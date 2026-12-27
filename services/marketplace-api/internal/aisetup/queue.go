package aisetup

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
)

// SQSSender is the one SQS call QueueJobs makes.
type SQSSender interface {
	SendMessage(ctx context.Context, in *sqs.SendMessageInput, opts ...func(*sqs.Options)) (*sqs.SendMessageOutput, error)
}

// jobMessage carries ids only: the run's content stays in the database.
type jobMessage struct {
	Stage     string `json:"stage"`
	RequestID string `json:"request_id"`
}

// QueueJobs hands each stage to the AI setup queue; the worker Lambda runs it (EventsHandler).
type QueueJobs struct {
	SQS SQSSender
	URL string
}

func (q *QueueJobs) Enqueue(ctx context.Context, stage, id string) error {
	b, err := json.Marshal(jobMessage{Stage: stage, RequestID: id})
	if err != nil {
		return err
	}
	_, err = q.SQS.SendMessage(ctx, &sqs.SendMessageInput{QueueUrl: aws.String(q.URL), MessageBody: aws.String(string(b))})
	return err
}

// StageRunner runs one stage of a run (Runner.Run).
type StageRunner interface {
	Run(ctx context.Context, stage, requestID string) error
}

// EventsHandler serves the Lambda Web Adapter's pass-through path, where it posts the SQS
// event. Every record is acknowledged: a stage records its own failure on the run, and a
// redelivered create would import the products twice. A crash or timeout leaves the
// message unacknowledged; the queue allows one receive, so it goes to the DLQ (alarmed).
func EventsHandler(stages StageRunner, log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var ev struct {
			Records []struct {
				MessageID string `json:"messageId"`
				Body      string `json:"body"`
			} `json:"Records"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&ev); err != nil || len(ev.Records) == 0 {
			http.Error(w, "not an SQS event", http.StatusBadRequest)
			return
		}
		for _, rec := range ev.Records {
			var m jobMessage
			if err := json.Unmarshal([]byte(rec.Body), &m); err != nil || m.Stage == "" || m.RequestID == "" {
				log.Error("aisetup: unreadable job message, dropped", "message_id", rec.MessageID)
				continue
			}
			// The worker's Lambda timeout is 15 minutes; stop a little before it.
			ctx, cancel := context.WithTimeout(r.Context(), 14*time.Minute)
			if err := stages.Run(ctx, m.Stage, m.RequestID); err != nil {
				log.Error("aisetup: stage failed", "stage", m.Stage, "request_id", m.RequestID, "err", err)
			}
			cancel()
		}
		w.WriteHeader(http.StatusOK)
	})
}

// GatewayClient reads the agent gateway machine client from its Secrets Manager value,
// {"client_id": "...", "client_secret": "..."}. Errors never include the value.
func GatewayClient(secret string) (id, clientSecret string, err error) {
	var c struct {
		ID     string `json:"client_id"`
		Secret string `json:"client_secret"`
	}
	if json.Unmarshal([]byte(secret), &c) != nil || c.ID == "" || c.Secret == "" {
		return "", "", errors.New("aisetup: AGENT_GATEWAY_CLIENT must be JSON with client_id and client_secret")
	}
	return c.ID, c.Secret, nil
}
