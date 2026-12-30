package assistedonboarding

import (
	"context"
	"slices"
	"time"
)

// The fake keeps one row per store; a closed run is replaced by the next draft.

func (r *fakeRepo) find(id string) *Request {
	for _, q := range r.reqs {
		if q.ID == id {
			return q
		}
	}
	return nil
}

func (r *fakeRepo) StartAI(_ context.Context, req Request, by string, at time.Time, st AIState) (bool, error) {
	q := r.find(req.ID)
	if q == nil || q.TenantID != req.TenantID || q.StoreID != req.StoreID || (q.Status != StatusDraft && q.Status != StatusFailed) {
		return false, nil
	}
	q.Status, q.Kind, q.AI, q.RequestedAt, q.ConsentBy, q.ConsentVersion = StatusReading, KindAI, st, &at, by, AIConsentVersion
	r.aiRuns++
	return true, nil
}

func (r *fakeRepo) UpdateAI(_ context.Context, id string, from []string, to string, st AIState) (bool, error) {
	q := r.find(id)
	if q == nil || q.Kind != KindAI || !slices.Contains(from, q.Status) {
		return false, nil
	}
	q.Status, q.AI = to, st
	return true, nil
}

func (r *fakeRepo) CountAIRuns(context.Context, string, time.Time) (int64, error) {
	return int64(r.aiRuns), nil
}

func (r *fakeRepo) AIConsentedAt(context.Context, string) (*time.Time, error) { return nil, nil }
func (r *fakeRepo) AIRunsLeft(context.Context, string) (int, error)           { return MaxAIRunsPerStore, nil }

func (r *fakeRepo) GrantAIRuns(context.Context, string, string, int, string, string) error {
	return nil
}

func (r *fakeRepo) CountTenantAIRuns(context.Context, string, time.Time) (int64, error) {
	return int64(r.aiRuns), nil
}

func (r *fakeRepo) ToStaff(_ context.Context, id string, from []string, note, by string, at time.Time) (bool, error) {
	if r.askedPerson {
		return false, ErrAlreadyAsked
	}
	q := r.find(id)
	if q == nil || q.Kind != KindAI || !slices.Contains(from, q.Status) {
		return false, nil
	}
	q.Status, q.Kind, q.MerchantNote, q.RequestedAt, q.ConsentBy, q.ConsentVersion = StatusRequested, KindStaff, note, &at, by, ConsentVersion
	r.askedPerson = true
	return true, nil
}

func (r *fakeRepo) IdleAIRuns(_ context.Context, statuses []string, before time.Time, _ int) ([]Request, error) {
	var out []Request
	for _, q := range r.reqs {
		if q.Kind == KindAI && slices.Contains(statuses, q.Status) && !q.UpdatedAt.After(before) {
			out = append(out, *q)
		}
	}
	return out, nil
}
