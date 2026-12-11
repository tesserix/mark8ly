package push

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

type fakeTokens struct {
	tokens  []Token
	listErr error
	deleted []string
}

func (f *fakeTokens) ListByStore(uuid.UUID) ([]Token, error) { return f.tokens, f.listErr }
func (f *fakeTokens) DeleteByToken(s string) error {
	f.deleted = append(f.deleted, s)
	return nil
}

type fakeSender struct {
	calls [][]string
	stale []string
	err   error
}

func (f *fakeSender) Send(tokens []string, _, _, _ string) (*SendResult, error) {
	f.calls = append(f.calls, tokens)
	if f.err != nil {
		return nil, f.err
	}
	return &SendResult{StaleTokens: f.stale}, nil
}

func TestDeliver_SendsToEveryDeviceAndPrunesStale(t *testing.T) {
	repo := &fakeTokens{tokens: []Token{{TokenStr: "a"}, {TokenStr: "b"}}}
	sender := &fakeSender{stale: []string{"b"}}
	sent, stale, err := Deliver(repo, sender, uuid.New(), "t", "b", "/orders/1")
	if err != nil || sent != 2 || stale != 1 {
		t.Fatalf("sent=%d stale=%d err=%v", sent, stale, err)
	}
	if len(sender.calls) != 1 || len(sender.calls[0]) != 2 {
		t.Fatalf("sender calls = %v", sender.calls)
	}
	if len(repo.deleted) != 1 || repo.deleted[0] != "b" {
		t.Fatalf("deleted = %v", repo.deleted)
	}
}

func TestDeliver_NoDevicesSendsNothing(t *testing.T) {
	sender := &fakeSender{}
	sent, _, err := Deliver(&fakeTokens{}, sender, uuid.New(), "t", "b", "")
	if err != nil || sent != 0 || len(sender.calls) != 0 {
		t.Fatalf("sent=%d err=%v calls=%v", sent, err, sender.calls)
	}
}

func TestDeliver_SendErrorIsReturned(t *testing.T) {
	boom := errors.New("expo down")
	_, _, err := Deliver(&fakeTokens{tokens: []Token{{TokenStr: "a"}}}, &fakeSender{err: boom}, uuid.New(), "t", "b", "")
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
}

func TestOutboxPublisher_NilIsSafe(t *testing.T) {
	var p *OutboxPublisher
	p.PublishPush(t.Context(), uuid.New(), "order", "t", "b", "")
	NewOutboxPublisher(nil, nil).PublishPush(t.Context(), uuid.New(), "order", "t", "b", "")
}
