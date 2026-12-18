package emailevents

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
)

const testSendID = "00000000-0000-4000-8000-000000000001"

// snsEnvelope wraps an SES event the way SNS delivers it to SQS with raw
// message delivery off: the SES JSON is a string in Message.
func snsEnvelope(t *testing.T, messageID, sesEvent string) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]string{
		"Type":      "Notification",
		"MessageId": messageID,
		"TopicArn":  "arn:aws:sns:ap-south-1:000000000000:MailEvents",
		"Message":   sesEvent,
		"Timestamp": "2026-12-18T10:00:05.000Z",
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

const sesPermanentBounce = `{
  "eventType": "Bounce",
  "bounce": {
    "bounceType": "Permanent",
    "bounceSubType": "General",
    "bouncedRecipients": [{"emailAddress": "nobody@example.com"}],
    "timestamp": "2026-12-18T10:00:04.000Z",
    "feedbackId": "feedback-0000-0001"
  },
  "mail": {
    "timestamp": "2026-12-18T10:00:00.000Z",
    "messageId": "message-0000-0001",
    "tags": {"send_id": ["` + testSendID + `"], "ses:configuration-set": ["Mail"]}
  }
}`

func TestParseSESEvent_PermanentBounce(t *testing.T) {
	ev, ok, err := ParseSESEvent(snsEnvelope(t, "sns-0000-0001", sesPermanentBounce))
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v, want an event", ok, err)
	}
	want := Event{
		EventID: "sns-0000-0001",
		SendID:  uuid.MustParse(testSendID),
		Type:    "email.bounced",
		At:      time.Date(2026, 12, 18, 10, 0, 5, 0, time.UTC),
	}
	if ev != want {
		t.Fatalf("got %+v, want %+v", ev, want)
	}
}

func TestParseSESEvent_Types(t *testing.T) {
	mk := func(body string) string {
		return `{` + body + `, "mail": {"messageId": "m", "tags": {"send_id": ["` + testSendID + `"]}}}`
	}
	cases := []struct {
		name, ses, wantType string
		wantOK              bool
	}{
		{"complaint", mk(`"eventType": "Complaint", "complaint": {"feedbackId": "f"}`), "email.complained", true},
		{"delivery", mk(`"eventType": "Delivery", "delivery": {}`), "email.delivered", true},
		{"transient bounce ignored", mk(`"eventType": "Bounce", "bounce": {"bounceType": "Transient"}`), "", false},
		{"undetermined bounce ignored", mk(`"eventType": "Bounce", "bounce": {"bounceType": "Undetermined"}`), "", false},
		{"send event ignored", mk(`"eventType": "Send"`), "", false},
		{"identity notification shape", mk(`"notificationType": "Complaint", "complaint": {}`), "email.complained", true},
		{"no send id ignored", `{"eventType": "Complaint", "mail": {"messageId": "m"}}`, "", false},
		{"bad send id ignored", `{"eventType": "Complaint", "mail": {"tags": {"send_id": ["nope"]}}}`, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ev, ok, err := ParseSESEvent(snsEnvelope(t, "sns-1", c.ses))
			if err != nil {
				t.Fatalf("err = %v", err)
			}
			if ok != c.wantOK || ev.Type != c.wantType {
				t.Fatalf("ok=%v type=%q, want ok=%v type=%q", ok, ev.Type, c.wantOK, c.wantType)
			}
		})
	}
}

func TestParseSESEvent_Malformed(t *testing.T) {
	for name, body := range map[string][]byte{
		"not json":         []byte("{"),
		"no message id":    []byte(`{"Type":"Notification","Message":"{}"}`),
		"message not json": snsEnvelope(t, "sns-1", "not json"),
	} {
		if _, _, err := ParseSESEvent(body); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
