package storefront

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/campaign"
	"github.com/mark8ly/marketplace-api/internal/stores"
)

// UnsubscribeHandler serves POST /storefront/stores/:storeSlug/unsubscribe, the
// target of the link and List-Unsubscribe header in every campaign email.
type UnsubscribeHandler struct {
	db     *gorm.DB
	signer *campaign.UnsubscribeSigner
	logger *slog.Logger
}

func NewUnsubscribeHandler(db *gorm.DB, signer *campaign.UnsubscribeSigner, logger *slog.Logger) *UnsubscribeHandler {
	return &UnsubscribeHandler{db: db, signer: signer, logger: logger}
}

// Unsubscribe always answers 200 {"unsubscribed": true} for a well-formed
// request, so the endpoint reveals nothing about who is on a list. Only a
// database failure is an error (the mail client or page retries).
func (h *UnsubscribeHandler) Unsubscribe(c *gin.Context) {
	var req struct {
		Token string `json:"token"`
	}
	_ = c.ShouldBindJSON(&req)
	recipientID, err := h.signer.Verify(req.Token)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"unsubscribed": true})
		return
	}
	store := c.MustGet("store").(*stores.Store)

	err = h.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var r struct {
			CampaignID    string
			CustomerEmail string
			Status        string
		}
		// The recipient must belong to a campaign of THIS store.
		res := tx.Raw(`SELECT cr.campaign_id, cr.customer_email, cr.status
			FROM campaign_recipients cr JOIN campaigns c ON c.id = cr.campaign_id
			WHERE cr.id = ? AND c.store_id = ? FOR UPDATE OF cr`, recipientID, store.ID).Scan(&r)
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		if err := tx.Exec(`UPDATE customer_profiles SET marketing_opt_in = false, updated_at = now()
			WHERE store_id = ? AND lower(email) = lower(?) AND marketing_opt_in`, store.ID, r.CustomerEmail).Error; err != nil {
			return err
		}
		if r.Status == "unsubscribed" {
			return nil // counted already; repeat clicks are harmless
		}
		if err := tx.Exec(`UPDATE campaign_recipients SET status = 'unsubscribed' WHERE id = ?`, recipientID).Error; err != nil {
			return err
		}
		return tx.Exec(`UPDATE campaigns SET unsubscribed = unsubscribed + 1 WHERE id = ?`, r.CampaignID).Error
	})
	if err != nil {
		h.logger.Error("campaign unsubscribe failed", "err", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal", "message": "please try again"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"unsubscribed": true})
}
