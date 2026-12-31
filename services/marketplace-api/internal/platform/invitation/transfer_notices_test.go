package invitation

import (
	"context"
	"testing"
	"time"
)

func TestTransferNotices(t *testing.T) {
	ctx := context.Background()
	confirmed := func(t *testing.T, f *transferFixture) {
		_, code := startedTransfer(t, f)
		if _, err := f.svc.ConfirmTransfer(ctx, tid, "uid-owner", code); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("accept posts one notice", func(t *testing.T) {
		f := newAcceptFixture(t)
		if err := f.svc.AcceptTransfer(ctx, tid, f.pendingToken(t), "uid-admin"); err != nil {
			t.Fatal(err)
		}
		assertNotices(t, f.notices, noticeTransferAccepted.title)
	})
	t.Run("cancel after the invite went posts one", func(t *testing.T) {
		f := newTransferFixture(t)
		confirmed(t, f)
		if err := f.svc.CancelTransfer(ctx, tid, "uid-owner"); err != nil {
			t.Fatal(err)
		}
		assertNotices(t, f.notices, noticeTransferCancelled.title)
	})
	t.Run("cancel before the code is confirmed posts none", func(t *testing.T) {
		f := newTransferFixture(t)
		startedTransfer(t, f)
		if err := f.svc.CancelTransfer(ctx, tid, "uid-owner"); err != nil {
			t.Fatal(err)
		}
		assertNotices(t, f.notices)
	})
	t.Run("expiry posts one", func(t *testing.T) {
		f := newTransferFixture(t)
		confirmed(t, f)
		f.now = f.now.Add(7*24*time.Hour + time.Second)
		if _, err := f.svc.GetTransfer(ctx, tid); err != nil {
			t.Fatal(err)
		}
		assertNotices(t, f.notices, noticeTransferExpired.title)
	})
	t.Run("removing the recipient of a sent invite posts one", func(t *testing.T) {
		f := newTransferFixture(t)
		confirmed(t, f)
		if err := f.svc.RemoveMember(ctx, removeInput(adminEmail, "uid-owner")); err != nil {
			t.Fatal(err)
		}
		assertNotices(t, f.notices, noticeTransferCancelled.title)
	})
}

func assertNotices(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("notices = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("notices = %q, want %q", got, want)
		}
	}
}
