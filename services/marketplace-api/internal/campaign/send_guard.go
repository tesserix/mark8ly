package campaign

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// AutoPausedReason is stored on a campaign the complaint/bounce guard paused.
const AutoPausedReason = "Paused automatically: too many spam complaints or bounces from recent campaigns. It can be resumed once complaints and bounces drop, or contact support."

// sendHealthWindow is how far back a store's campaign sends are counted.
const sendHealthWindow = 30 * 24 * time.Hour

// SendHealth is a store's campaign mail outcome over the last 30 days.
// Reached counts sends SES accepted (sent, delivered, bounced, complained).
type SendHealth struct {
	Reached    int64
	Complaints int64
	Bounces    int64
}

// OverLimit reports whether the store's campaigns draw too many complaints or
// bounces to keep sending. Small samples never trip it: a handful of
// complaints on a first campaign is noise, not a pattern.
func (h SendHealth) OverLimit() bool {
	n := h.Reached
	if n < 100 {
		return false
	}
	// Integer cross-multiplication: complaints/n > 0.5%  <=>  complaints*1000 > n*5.
	if h.Complaints*1000 > n*5 {
		return true
	}
	if n >= 500 && h.Complaints*1000 > n*1 {
		return true
	}
	return h.Bounces*100 > n*5
}

// ComplaintRate and BounceRate are for logs only.
func (h SendHealth) ComplaintRate() float64 { return rate(h.Complaints, h.Reached) }
func (h SendHealth) BounceRate() float64    { return rate(h.Bounces, h.Reached) }

func rate(part, whole int64) float64 {
	if whole == 0 {
		return 0
	}
	return float64(part) / float64(whole)
}

// LoadSendHealth counts the store's campaign sends over the last 30 days.
// Campaign sends are logged with kind 'campaign' (EmailDispatcher).
func LoadSendHealth(ctx context.Context, db *gorm.DB, storeID uuid.UUID) (SendHealth, error) {
	var h SendHealth
	err := db.WithContext(ctx).Raw(`
		SELECT count(*) FILTER (WHERE status IN ('sent', 'delivered', 'bounced', 'complained')) AS reached,
		       count(*) FILTER (WHERE status = 'complained') AS complaints,
		       count(*) FILTER (WHERE status = 'bounced') AS bounces
		  FROM email_sends
		 WHERE store_id = ? AND kind = 'campaign' AND created_at > ?`,
		storeID, time.Now().Add(-sendHealthWindow)).Scan(&h).Error
	if err != nil {
		return SendHealth{}, fmt.Errorf("campaign: send health: %w", err)
	}
	return h, nil
}
