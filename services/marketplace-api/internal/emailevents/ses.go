package emailevents

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/mark8ly/marketplace-api/internal/emaillog"
)

// ParseSESEvent reads one SES event as SNS delivers it to SQS (raw message
// delivery off): an SNS envelope whose Message is the SES event JSON.
//
// It returns ok=false, with no error, for events deliberately ignored: a
// transient or undetermined bounce (SES is still retrying, or the outcome is
// unknown), an event type with no status, or mail without our send id (the
// Cognito codes). An error means the message can never be read.
//
// The SNS MessageId is the dedupe key: SNS keeps it across its own retries,
// and SES publishes each event once.
func ParseSESEvent(body []byte) (ev Event, ok bool, err error) {
	var env struct {
		MessageID string `json:"MessageId"`
		Message   string `json:"Message"`
		Timestamp string `json:"Timestamp"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return Event{}, false, err
	}
	if env.MessageID == "" {
		return Event{}, false, errors.New("emailevents: sns envelope has no MessageId")
	}
	var ses struct {
		EventType        string `json:"eventType"`
		NotificationType string `json:"notificationType"` // identity notifications use this name
		Bounce           struct {
			BounceType string `json:"bounceType"`
		} `json:"bounce"`
		Mail struct {
			Tags map[string][]string `json:"tags"`
		} `json:"mail"`
	}
	if err := json.Unmarshal([]byte(env.Message), &ses); err != nil {
		return Event{}, false, err
	}

	kind := ses.EventType
	if kind == "" {
		kind = ses.NotificationType
	}
	var typ string
	switch {
	case kind == "Bounce" && ses.Bounce.BounceType == "Permanent":
		typ = "email.bounced"
	case kind == "Complaint":
		typ = "email.complained"
	case kind == "Delivery":
		typ = "email.delivered"
	default:
		return Event{}, false, nil
	}

	tag := ses.Mail.Tags[emaillog.CustomArgSendID]
	if len(tag) == 0 {
		return Event{}, false, nil
	}
	sendID, err := uuid.Parse(tag[0])
	if err != nil {
		return Event{}, false, nil
	}
	return Event{
		EventID: env.MessageID,
		SendID:  sendID,
		Type:    typ,
		At:      parseEventTime(env.Timestamp, time.Now()),
	}, true, nil
}
