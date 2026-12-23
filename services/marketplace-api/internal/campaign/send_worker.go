package campaign

import (
	"context"
	"errors"
	"fmt"
	"github.com/mark8ly/marketplace-api/internal/domain"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/campaignbudget"
	"github.com/mark8ly/marketplace-api/internal/email"
	"github.com/mark8ly/marketplace-api/internal/notification"
)

// BudgetReserver is the narrow interface SendWorker needs from the
// campaignbudget service. *campaignbudget.Service satisfies this. The
// indirection keeps the campaign package decoupled from the campaignbudget
// concretely so tests can inject a stub.
type BudgetReserver interface {
	Reserve(ctx context.Context, storeID uuid.UUID, recipientCount int) (int, error)
}

const (
	// SendBatchSize is the number of recipients per dispatch batch.
	SendBatchSize = 500
	// SendBatchDelay is the inter-batch delay.
	SendBatchDelay = 1 * time.Second
	// HeartbeatInterval is the heartbeat update interval.
	HeartbeatInterval = 5 * time.Second
	// StaleDuration is the threshold for stuck campaign detection.
	StaleDuration = 15 * time.Minute
	// PollInterval is the worker poll interval for new sendable campaigns.
	PollInterval = 5 * time.Second
)

// StoreNotifier posts a staff notification. *notification.Service satisfies it.
type StoreNotifier interface {
	Create(ctx context.Context, n *notification.Notification) error
}

// ThemeLoader resolves a CampaignTheme for a given store at send time.
// Kept as a narrow interface so we don't couple the campaign package to
// branding or stores internals. The send worker calls it ONCE per
// campaign dispatch so the merchant's branding is fetched in a single
// query, not once per recipient.
type ThemeLoader interface {
	LoadTheme(ctx context.Context, storeID uuid.UUID) (CampaignTheme, error)
}

// SendWorkerConfig bundles send worker dependencies.
type SendWorkerConfig struct {
	DB          *gorm.DB
	Repo        Repository
	Dispatcher  Dispatcher
	ThemeLoader ThemeLoader    // optional — nil falls back to default theme
	Budget      BudgetReserver // optional — nil disables per-batch quota enforcement
	Notifier    StoreNotifier  // optional — tells the store its campaigns were auto-paused
	// Unsubscribe signs each recipient's opt-out link. Required: without it
	// the worker pauses the campaign instead of sending mail that breaks
	// anti-spam law and Gmail/Yahoo's bulk-sender rules.
	Unsubscribe *UnsubscribeSigner
	// StorefrontBaseURLTemplate builds the store's base URL ("https://{slug}.mark8ly.com").
	StorefrontBaseURLTemplate string
	Logger                    *slog.Logger
}

// SendWorker polls for campaigns in "sending" status and dispatches
// recipients in batches.
type SendWorker struct {
	db          *gorm.DB
	repo        Repository
	dispatcher  Dispatcher
	themeLoader ThemeLoader
	budget      BudgetReserver
	notifier    StoreNotifier
	unsub       *UnsubscribeSigner
	baseURLTmpl string
	logger      *slog.Logger
}

// NewSendWorker constructs a send worker.
func NewSendWorker(cfg SendWorkerConfig) *SendWorker {
	return &SendWorker{
		db:          cfg.DB,
		repo:        cfg.Repo,
		dispatcher:  cfg.Dispatcher,
		themeLoader: cfg.ThemeLoader,
		budget:      cfg.Budget,
		notifier:    cfg.Notifier,
		unsub:       cfg.Unsubscribe,
		baseURLTmpl: cfg.StorefrontBaseURLTemplate,
		logger:      cfg.Logger,
	}
}

// RecoverStuckCampaigns finds campaigns with status='sending' and stale
// heartbeat, resets them to 'paused'. Same pattern as csvjob.RecoverOrphanedJobs.
func RecoverStuckCampaigns(ctx context.Context, repo Repository, db *gorm.DB, staleDuration time.Duration, logger *slog.Logger) error {
	campaigns, err := repo.FindStuckCampaigns(ctx, db, staleDuration)
	if err != nil {
		return fmt.Errorf("campaign: recover stuck: %w", err)
	}
	for _, c := range campaigns {
		logger.Info("campaign: recovering stuck campaign", "campaign_id", c.ID, "heartbeat_at", c.HeartbeatAt)
		if err := repo.UpdateCampaignStatus(db, c.ID, StatusPaused); err != nil {
			logger.Error("campaign: recover stuck", "campaign_id", c.ID, "err", err)
		}
	}
	return nil
}

// Run starts the send worker polling loop. Blocks until ctx is cancelled.
func (w *SendWorker) Run(ctx context.Context) {
	ticker := time.NewTicker(PollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.pollAndDispatch(ctx)
		}
	}
}

// pollAndDispatch finds sendable and scheduled-ready campaigns and
// processes them. Uses FindSendableCampaigns (HIGH FIX 2) instead of
// ListCampaignsByStore with uuid.Nil.
func (w *SendWorker) pollAndDispatch(ctx context.Context) {
	// Activate scheduled campaigns whose scheduled_at has passed.
	ready, err := w.repo.FindScheduledReady(ctx, w.db)
	if err != nil {
		w.logger.Error("campaign: find scheduled ready", "err", err)
	}
	for _, c := range ready {
		w.logger.Info("campaign: activating scheduled campaign", "campaign_id", c.ID)
		if err := w.repo.UpdateCampaignStatus(w.db, c.ID, StatusSending); err != nil {
			w.logger.Error("campaign: activate scheduled", "campaign_id", c.ID, "err", err)
		}
	}

	// Find campaigns in 'sending' status (cross-store).
	campaigns, err := w.repo.FindSendableCampaigns(ctx, w.db)
	if err != nil {
		w.logger.Error("campaign: find sendable", "err", err)
		return
	}
	for _, c := range campaigns {
		if err := w.dispatchCampaign(ctx, c); err != nil {
			w.logger.Error("campaign: dispatch error", "campaign_id", c.ID, "err", err)
		}
	}
}

func (w *SendWorker) dispatchCampaign(ctx context.Context, c Campaign) error {
	// Start heartbeat ticker.
	heartbeatCtx, heartbeatCancel := context.WithCancel(ctx)
	defer heartbeatCancel()
	go w.heartbeatLoop(heartbeatCtx, c.ID)

	// Pull campaign-level fields once — they don't change per recipient.
	subject := ""
	if c.Subject != nil {
		subject = *c.Subject
	}
	body := ""
	if c.Content != nil {
		body = *c.Content
	}

	// Load the merchant's storefront theme once per campaign dispatch.
	// Render the HTML + text envelope once — emails to all recipients of
	// this campaign share the same body, so rendering per-recipient would
	// be pure waste.
	theme := CampaignTheme{}
	if w.themeLoader != nil {
		loaded, err := w.themeLoader.LoadTheme(ctx, c.StoreID)
		if err != nil {
			w.logger.Warn("campaign: theme load failed — using defaults",
				"campaign_id", c.ID, "store_id", c.StoreID, "err", err)
		} else {
			theme = loaded
		}
	}
	if w.unsub == nil || w.baseURLTmpl == "" || theme.StoreSlug == "" {
		w.logger.Error("campaign: no unsubscribe link possible; pausing",
			"campaign_id", c.ID, "store_id", c.StoreID)
		if updErr := w.repo.UpdateCampaignStatus(w.db, c.ID, StatusPaused); updErr != nil {
			w.logger.Error("campaign: failed to pause", "campaign_id", c.ID, "err", updErr)
		}
		return nil
	}
	storeBase := domain.StorefrontBaseURL(ctx, w.db, c.StoreID, theme.StoreSlug, w.baseURLTmpl)
	// Rendered once with a placeholder link, filled per recipient below.
	theme.Unsubscribe = unsubscribePlaceholder
	htmlBody, err := RenderCampaignHTML(subject, body, theme)
	if err != nil {
		return fmt.Errorf("render html: %w", err)
	}
	textBody, err := RenderCampaignText(subject, body, theme)
	if err != nil {
		return fmt.Errorf("render text: %w", err)
	}

	for {
		// Fetch next batch of pending recipients.
		recipients, err := w.repo.GetPendingRecipients(ctx, w.db, c.ID, SendBatchSize)
		if err != nil {
			return fmt.Errorf("fetch pending: %w", err)
		}
		if len(recipients) == 0 {
			break // All dispatched.
		}

		// A store whose campaigns draw complaints or bounces stops sending
		// before it hurts the campaign domain's reputation for every store.
		if paused, err := w.pauseIfUnhealthy(ctx, c); err != nil || paused {
			return err
		}

		// Reserve monthly campaign-email budget BEFORE dispatching the batch.
		// Atomic decrement via campaignbudget.Reserve ensures the cap is
		// enforced even when multiple send workers race on the same store.
		// On exhaustion the campaign is paused — the merchant can resume
		// after upgrading or after monthly_reset rolls the bucket forward.
		// Per-tenant safety: store_id keys the budget row, so two stores in
		// the same tenant have independent quotas.
		if w.budget != nil {
			if _, err := w.budget.Reserve(ctx, c.StoreID, len(recipients)); err != nil {
				switch {
				case errors.Is(err, campaignbudget.ErrBudgetExhausted):
					w.logger.Warn("campaign: monthly email cap reached; pausing",
						"campaign_id", c.ID, "store_id", c.StoreID,
						"tenant_id", c.TenantID, "batch_size", len(recipients))
					if updErr := w.repo.UpdateCampaignStatus(w.db, c.ID, StatusPaused); updErr != nil {
						w.logger.Error("campaign: failed to pause after cap reached",
							"campaign_id", c.ID, "err", updErr)
					}
					return nil
				case errors.Is(err, campaignbudget.ErrNoBudgetRow):
					// Should not happen if monthly_reset cron is running. Pause
					// the campaign and surface the issue rather than silently
					// over-sending.
					w.logger.Error("campaign: no budget row; pausing for ops",
						"campaign_id", c.ID, "store_id", c.StoreID)
					if updErr := w.repo.UpdateCampaignStatus(w.db, c.ID, StatusPaused); updErr != nil {
						w.logger.Error("campaign: failed to pause after missing budget row",
							"campaign_id", c.ID, "err", updErr)
					}
					return fmt.Errorf("campaign budget row missing for store %s", c.StoreID)
				default:
					return fmt.Errorf("campaign budget reserve: %w", err)
				}
			}
		}

		// progressed counts recipients that left `pending` this batch. See the
		// guard below the loop for why it is the loop's real termination
		// condition (#348C).
		progressed := 0
		for _, r := range recipients {
			page, oneClick := UnsubscribeURLs(storeBase, w.unsub.Token(r.ID))
			outbound := OutboundEmail{
				Recipient:  r.CustomerEmail,
				Subject:    subject,
				HTMLBody:   strings.ReplaceAll(htmlBody, unsubscribePlaceholder, page),
				TextBody:   strings.ReplaceAll(textBody, unsubscribePlaceholder, page),
				Headers:    UnsubscribeHeaders(oneClick),
				TenantID:   c.TenantID.String(),
				CampaignID: c.ID.String(),
				StoreID:    c.StoreID.String(),
				Sender: email.StoreSender{
					Name:         theme.StoreName,
					Slug:         theme.StoreSlug,
					ContactEmail: theme.StoreContactEmail,
				},
			}
			if err := w.dispatcher.Send(ctx, outbound); err != nil {
				w.logger.Error("campaign: dispatch failed",
					"campaign_id", c.ID,
					"err", err)
				_ = w.repo.IncrementAnalytics(w.db, c.ID, AnalyticsFailed)
				// Move the row to a TERMINAL state (#348C). Leaving it
				// `pending` was not merely a reporting gap: GetPendingRecipients
				// selects on that status and the batch loop below only exits on
				// an EMPTY batch, so a permanently-failing recipient was
				// re-fetched and re-attempted forever, re-reserving campaign
				// budget on every pass. Measured before this fix: 3 recipients,
				// 45 dispatch attempts in 15 seconds.
				if uErr := w.repo.UpdateRecipientStatus(w.db, r.ID, RecipientFailed); uErr != nil {
					w.logger.Error("campaign: mark recipient failed",
						"id", r.ID, "err", uErr)
					continue
				}
				progressed++
				continue
			}

			if err := w.repo.UpdateRecipientStatus(w.db, r.ID, RecipientSent); err != nil {
				// The email WAS sent; only recording it failed. Deliberately
				// NOT marked failed — that would misreport a delivered
				// message. The row stays `pending`, which the no-progress
				// guard below turns into a halt rather than a resend loop.
				w.logger.Error("campaign: update recipient", "id", r.ID, "err", err)
				_ = w.repo.IncrementAnalytics(w.db, c.ID, AnalyticsFailed)
				continue
			}
			progressed++
			_ = w.repo.IncrementAnalytics(w.db, c.ID, AnalyticsDelivered)
		}

		// A batch that moved nobody out of `pending` will return the SAME rows
		// next time, forever. Halting is the only safe answer: continuing
		// re-sends to everyone the dispatcher already accepted, and burns the
		// store's monthly email budget one batch at a time. Whatever caused it
		// needs a human, so this surfaces as an error rather than a silent
		// return (#348C).
		if progressed == 0 {
			return fmt.Errorf(
				"campaign %s: batch of %d recipients made no progress; halting to avoid resending",
				c.ID, len(recipients))
		}

		// Check for pause/cancel.
		refreshed, err := w.repo.GetCampaignByID(ctx, w.db, c.ID)
		if err != nil {
			return err
		}
		if refreshed.Status == StatusPaused || refreshed.Status == StatusCancelled {
			w.logger.Info("campaign: stopped by user", "campaign_id", c.ID, "status", refreshed.Status)
			return nil
		}

		// Inter-batch delay.
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(SendBatchDelay):
		}
	}

	// Mark campaign as sent.
	now := time.Now()
	if err := w.repo.SetSentAt(w.db, c.ID, now); err != nil {
		return err
	}
	return w.repo.UpdateCampaignStatus(w.db, c.ID, StatusSent)
}

// pauseIfUnhealthy pauses the campaign, with AutoPausedReason, when the
// store's recent campaign mail is over the complaint or bounce limit.
func (w *SendWorker) pauseIfUnhealthy(ctx context.Context, c Campaign) (bool, error) {
	h, err := LoadSendHealth(ctx, w.db, c.StoreID)
	if err != nil {
		return false, err
	}
	if !h.OverLimit() {
		return false, nil
	}
	w.logger.Warn("campaign: complaint or bounce rate over the limit; pausing",
		"campaign_id", c.ID, "store_id", c.StoreID, "sends", h.Reached,
		"complaint_rate", h.ComplaintRate(), "bounce_rate", h.BounceRate())
	current, err := w.repo.GetCampaignByID(ctx, w.db, c.ID)
	if err != nil {
		return false, err
	}
	reason := AutoPausedReason
	current.Status, current.PausedReason = StatusPaused, &reason
	if err := w.repo.UpdateCampaign(w.db, current); err != nil {
		return false, fmt.Errorf("campaign: auto-pause: %w", err)
	}
	if w.notifier != nil {
		msg := fmt.Sprintf("%q was paused: too many recipients marked your recent campaigns as spam or their addresses bounced. It can be resumed once complaints and bounces drop, or contact support.", c.Name)
		if err := w.notifier.Create(ctx, &notification.Notification{
			TenantID: c.TenantID, StoreID: c.StoreID,
			Type: notification.TypeSystemAlert, Title: "Campaign paused automatically", Message: &msg,
		}); err != nil {
			w.logger.Error("campaign: auto-pause notification", "campaign_id", c.ID, "err", err)
		}
	}
	return true, nil
}

func (w *SendWorker) heartbeatLoop(ctx context.Context, campaignID uuid.UUID) {
	ticker := time.NewTicker(HeartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := w.repo.UpdateHeartbeat(w.db, campaignID); err != nil {
				w.logger.Error("campaign: heartbeat", "campaign_id", campaignID, "err", err)
			}
		}
	}
}
