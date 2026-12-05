package audit

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"testing"
)

// Emit hands the event body to the ingest handler at Path, in-process.
func TestEmitCallsTheIngestHandler(t *testing.T) {
	var gotPath string
	var got Event
	ingest := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.Method + " " + r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode: %v", err)
		}
		w.WriteHeader(http.StatusAccepted)
	})
	New(ingest, slog.New(slog.DiscardHandler)).Emit(context.Background(), Event{
		TenantID: "t-1", Action: "user.signed_in", ResourceType: "user", ActorUserID: "u-1", IPAddress: "203.0.113.7",
	})
	if gotPath != "POST "+Path || got.TenantID != "t-1" || got.ActorUserID != "u-1" || got.IPAddress != "203.0.113.7" {
		t.Fatalf("ingest got %s %+v", gotPath, got)
	}
}

func TestEmitWithoutIngestIsANoOp(t *testing.T) {
	var c *Client
	c.Emit(context.Background(), Event{TenantID: "t", Action: "a", ResourceType: "r"})
	New(nil, nil).EmitAsync(Event{TenantID: "t", Action: "a", ResourceType: "r"})
}
