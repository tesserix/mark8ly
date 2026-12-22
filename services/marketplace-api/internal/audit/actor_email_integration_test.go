//go:build integration

package audit_test

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/audit"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// F74: admin calls that forward only the user id were shown as "System" on
// the audit page. The emitter now fills the email from user_profiles.
func TestEmitSync_FillsActorEmailFromUserProfile(t *testing.T) {
	db := testdb.NewDB(t, "audit_logs", "user_profiles")
	e := newRealEmitter(t, db)
	tenantID, userID := uuid.New(), uuid.New()
	email := "owner-" + userID.String()[:8] + "@example.com"
	require.NoError(t, db.Exec(`INSERT INTO user_profiles (user_id, email) VALUES (?, ?)`, userID.String(), email).Error)

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/", nil)
	c.Set("tenant_id", tenantID.String())
	c.Set("user_id", userID.String())

	require.NoError(t, e.EmitSync(c, audit.Event{Action: "gift_card.issued", ResourceType: "gift_card", ResourceID: "x"}))

	var got audit.Entry
	require.NoError(t, db.Where("tenant_id = ?", tenantID).First(&got).Error)
	require.NotNil(t, got.ActorEmail)
	require.Equal(t, email, *got.ActorEmail)
	require.Equal(t, audit.ActorUser, got.ActorType)

	// A user with no profile row is still written, just without an email.
	c.Set("user_id", uuid.NewString())
	require.NoError(t, e.EmitSync(c, audit.Event{Action: "coupon.created", ResourceType: "coupon", ResourceID: "y"}))
}
