package assistedonboarding

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

type fakeMailer struct{ sent []string }

func (m *fakeMailer) MailOwner(_ context.Context, kind string, r Request) {
	m.sent = append(m.sent, kind+":"+r.ID)
}

func (r *fakeRepo) Review(_ context.Context, req Request, to string, change *ChangeRequest, actor string, at time.Time) (bool, error) {
	q, ok := r.reqs[req.StoreID]
	if !ok || q.ID != req.ID || q.TenantID != req.TenantID || q.Status != StatusReadyForReview {
		return false, nil
	}
	if change != nil {
		if len(q.ChangeRequests) >= MaxChangeRounds {
			return false, nil
		}
		q.ChangeRequests = append(q.ChangeRequests, *change)
	}
	if to == StatusCompleted {
		q.CompletedAt = &at
	}
	q.Status = to
	r.actors = append(r.actors, actor)
	return true, nil
}

func (r *fakeRepo) DueForAutoApprove(_ context.Context, before time.Time, _ int) ([]Request, error) {
	return r.pick(func(q *Request) bool {
		return q.Status == StatusReadyForReview && q.ReviewRequestedAt != nil && !q.ReviewRequestedAt.After(before)
	}), nil
}

// readyForReview submits a request for t1/s1 and sends it for review.
func readyForReview(t *testing.T) (*Service, *fakeRepo, *fakeMailer, *File) {
	t.Helper()
	s, r, st, _ := setup()
	m := &fakeMailer{}
	s.WithOwnerMail(m)
	f := upload(t, s, st, "t1", "s1", "data/a.csv", "text/csv", 10)
	req, err := s.Submit(context.Background(), "t1", "s1", "u1", "", true)
	require.NoError(t, err)
	got, err := s.SetStatus(context.Background(), req.ID, StatusReadyForReview, "", "sam")
	require.NoError(t, err)
	require.Equal(t, StatusReadyForReview, got.Status)
	require.NotNil(t, got.ReviewRequestedAt)
	return s, r, m, f
}

func TestSendForReviewMailsTheOwner(t *testing.T) {
	_, r, m, _ := readyForReview(t)
	require.Equal(t, []string{MailReviewReady + ":" + r.reqs["s1"].ID}, m.sent)
}

func TestStaffCannotCompleteWithoutOwnerReview(t *testing.T) {
	s, _, _, _ := setup()
	req, err := s.Submit(context.Background(), "t1", "s1", "u1", "help", true)
	require.NoError(t, err)
	_, err = s.SetStatus(context.Background(), req.ID, StatusCompleted, "", "")
	require.ErrorIs(t, err, apperrors.ErrInvalidTransition)
	_, err = s.SetStatus(context.Background(), req.ID, StatusReadyForReview, "", "")
	require.NoError(t, err)
	_, err = s.SetStatus(context.Background(), req.ID, StatusCompleted, "", "")
	require.ErrorIs(t, err, apperrors.ErrInvalidTransition, "only the owner completes a request under review")
}

func TestOwnerApprovesAndStaffAccessEnds(t *testing.T) {
	s, r, _, f := readyForReview(t)
	ctx := context.Background()
	got, err := s.Approve(ctx, "t1", "s1", "u1")
	require.NoError(t, err)
	require.Equal(t, StatusCompleted, got.Status)
	require.NotNil(t, got.CompletedAt, "approval starts the retention clock")
	require.Equal(t, []string{"u1"}, r.actors)
	_, err = s.DownloadURL(ctx, got.ID, f.ID)
	require.ErrorIs(t, err, apperrors.ErrForbidden)
	_, err = s.Approve(ctx, "t1", "s1", "u1")
	require.ErrorIs(t, err, apperrors.ErrInvalidTransition)
}

func TestOwnerRequestsChangesTwiceThenOnlyApproves(t *testing.T) {
	s, r, _, f := readyForReview(t)
	ctx := context.Background()
	id := r.reqs["s1"].ID
	for round := 1; round <= MaxChangeRounds; round++ {
		got, err := s.RequestChanges(ctx, "t1", "s1", "u1", "  Fix the logo  ")
		require.NoError(t, err)
		require.Equal(t, StatusChangesRequested, got.Status)
		require.Len(t, got.ChangeRequests, round)
		require.Equal(t, "Fix the logo", got.ChangeRequests[round-1].Note)
		require.False(t, got.ChangeRequests[round-1].At.IsZero())
		_, err = s.DownloadURL(ctx, id, f.ID)
		require.NoError(t, err, "staff keep file access while making changes")
		_, err = s.SetStatus(ctx, id, StatusReadyForReview, "", "")
		require.NoError(t, err)
	}
	_, err := s.RequestChanges(ctx, "t1", "s1", "u1", "one more")
	require.ErrorIs(t, err, apperrors.ErrChangeRoundsExhausted)
	got, err := s.Approve(ctx, "t1", "s1", "u1")
	require.NoError(t, err)
	require.Equal(t, StatusCompleted, got.Status)
}

func TestRequestChangesNeedsAShortNote(t *testing.T) {
	s, _, _, _ := readyForReview(t)
	for _, note := range []string{"", "   ", strings.Repeat("é", MaxChangeNoteRunes+1)} {
		_, err := s.RequestChanges(context.Background(), "t1", "s1", "u1", note)
		require.ErrorIs(t, err, apperrors.ErrValidationFailed)
	}
	_, err := s.RequestChanges(context.Background(), "t1", "s1", "u1", strings.Repeat("é", MaxChangeNoteRunes))
	require.NoError(t, err)
}

func TestReviewIsScopedToTheOwnersTenantAndState(t *testing.T) {
	s, _, _, _ := readyForReview(t)
	ctx := context.Background()
	_, err := s.Approve(ctx, "t2", "s1", "u9")
	require.ErrorIs(t, err, apperrors.ErrNotFound)
	_, err = s.RequestChanges(ctx, "t2", "s1", "u9", "x")
	require.ErrorIs(t, err, apperrors.ErrNotFound)
	_, err = s.Approve(ctx, "t1", "s-other", "u1")
	require.ErrorIs(t, err, apperrors.ErrNotFound)

	s2, _, _, _ := setup()
	_, err = s2.Submit(ctx, "t1", "s1", "u1", "help", true)
	require.NoError(t, err)
	_, err = s2.Approve(ctx, "t1", "s1", "u1")
	require.ErrorIs(t, err, apperrors.ErrInvalidTransition, "nothing to approve before staff send it for review")
	_, err = s2.RequestChanges(ctx, "t1", "s1", "u1", "x")
	require.ErrorIs(t, err, apperrors.ErrInvalidTransition)
}

func TestUnansweredReviewIsApprovedAfterSevenDays(t *testing.T) {
	s, r, m, _ := readyForReview(t)
	ctx := context.Background()
	sent := *r.reqs["s1"].ReviewRequestedAt

	s.now = func() time.Time { return sent.Add(AutoApproveDays*24*time.Hour - time.Minute) }
	res, err := s.RunRetention(ctx)
	require.NoError(t, err)
	require.Zero(t, res.AutoApproved)
	require.Equal(t, StatusReadyForReview, r.reqs["s1"].Status)

	s.now = func() time.Time { return sent.Add(AutoApproveDays * 24 * time.Hour) }
	res, err = s.RunRetention(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, res.AutoApproved)
	require.Equal(t, StatusCompleted, r.reqs["s1"].Status)
	require.Equal(t, []string{""}, r.actors, "the system approves, not a user")
	require.Equal(t, MailAutoApproved+":"+r.reqs["s1"].ID, m.sent[len(m.sent)-1])
}

func TestAutoApproveAt(t *testing.T) {
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	require.Nil(t, (&Request{Status: StatusInProgress}).AutoApproveAt())
	require.Nil(t, (&Request{Status: StatusReadyForReview}).AutoApproveAt())
	require.Equal(t, at.AddDate(0, 0, 7), *(&Request{Status: StatusReadyForReview, ReviewRequestedAt: &at}).AutoApproveAt())
}
