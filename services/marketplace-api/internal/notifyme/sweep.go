package notifyme

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	htmltemplate "html/template"
	"log/slog"
	"net/url"
	"strings"
	texttemplate "text/template"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/email"
	"github.com/mark8ly/marketplace-api/internal/giftcard"
	"github.com/mark8ly/marketplace-api/internal/product"
	"github.com/mark8ly/marketplace-api/pkg/money"
)

// SweepBatch caps how many signups one run claims.
const SweepBatch = 200

// ThemeLoader resolves a store's email branding and storefront URL.
// giftcard.StoreThemeLoader satisfies it.
type ThemeLoader interface {
	LoadTheme(ctx context.Context, storeID uuid.UUID) (giftcard.GiftCardEmailTheme, string, error)
}

// Sweeper sends the one back-in-stock email each pending signup is owed.
type Sweeper struct {
	db     *gorm.DB
	sender email.Sender
	from   string
	themes ThemeLoader
	logger *slog.Logger
}

// NewSweeper constructs a Sweeper. from is the platform From address
// (cfg.EmailFrom); the store's identity is applied on top of it.
func NewSweeper(db *gorm.DB, sender email.Sender, from string, themes ThemeLoader, logger *slog.Logger) *Sweeper {
	return &Sweeper{db: db, sender: sender, from: from, themes: themes, logger: logger}
}

type claimed struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	StoreID   uuid.UUID
	ProductID uuid.UUID
	VariantID *uuid.UUID
	Email     string
}

type sendDetail struct {
	Title        string
	Handle       string
	Price        decimal.Decimal
	CurrencyCode string
	Option       string
}

// Run claims up to SweepBatch due signups, sends each one's email and
// returns how many were sent. A signup is due when its product is published
// and its variant (any variant, for a per-product mobile signup) is in stock
// by product.InStockSQL — the rule the product page uses.
//
// Claiming sets notified_at before sending, so a second worker running at the
// same time skips those rows. A failed send clears notified_at again so the
// next run retries it.
func (s *Sweeper) Run(ctx context.Context) (int, error) {
	var rows []claimed
	err := s.db.WithContext(ctx).Raw(`
		WITH due AS (
		  SELECT sub.id
		    FROM product_notify_subscriptions sub
		    JOIN products p ON p.id = sub.product_id AND p.store_id = sub.store_id
		   WHERE sub.notified_at IS NULL
		     AND sub.notify_type = ?
		     AND p.status = ? AND p.deleted_at IS NULL
		     AND p.published_at IS NOT NULL AND p.published_at <= now()
		     AND EXISTS (
		       SELECT 1 FROM product_variants v
		        WHERE v.product_id = sub.product_id AND v.deleted_at IS NULL
		          AND (sub.variant_id IS NULL OR v.id = sub.variant_id)
		          AND `+product.InStockSQL("v")+`)
		   ORDER BY sub.store_id, sub.created_at
		   LIMIT ?
		   FOR UPDATE OF sub SKIP LOCKED
		)
		UPDATE product_notify_subscriptions sub
		   SET notified_at = now()
		  FROM due
		 WHERE sub.id = due.id AND sub.notified_at IS NULL
		RETURNING sub.id, sub.tenant_id, sub.store_id, sub.product_id, sub.variant_id, sub.email`,
		TypeBackInStock, product.StatusActive, SweepBatch,
	).Scan(&rows).Error
	if err != nil {
		return 0, fmt.Errorf("notifyme: claim due signups: %w", err)
	}

	sent := 0
	byStore := map[uuid.UUID][]claimed{}
	var order []uuid.UUID
	for _, r := range rows {
		if _, ok := byStore[r.StoreID]; !ok {
			order = append(order, r.StoreID)
		}
		byStore[r.StoreID] = append(byStore[r.StoreID], r)
	}
	for _, storeID := range order {
		theme, storefrontURL, err := s.themes.LoadTheme(ctx, storeID)
		if err != nil {
			s.logger.ErrorContext(ctx, "notifyme: load store theme; retrying next run", "store_id", storeID, "err", err)
			for _, r := range byStore[storeID] {
				s.release(ctx, r.ID)
			}
			continue
		}
		for _, r := range byStore[storeID] {
			if err := s.send(ctx, r, theme, storefrontURL); err != nil {
				s.logger.ErrorContext(ctx, "notifyme: back-in-stock send failed; retrying next run",
					"subscription_id", r.ID, "store_id", storeID, "err", err)
				s.release(ctx, r.ID)
				continue
			}
			sent++
		}
	}
	return sent, nil
}

func (s *Sweeper) release(ctx context.Context, id uuid.UUID) {
	// A newer pending signup for the same address makes this fail on the
	// unique index; that one will be sent instead, so the error is only logged.
	if err := s.db.WithContext(ctx).Exec(
		`UPDATE product_notify_subscriptions SET notified_at = NULL WHERE id = ?`, id).Error; err != nil {
		s.logger.ErrorContext(ctx, "notifyme: release claimed signup", "subscription_id", id, "err", err)
	}
}

func (s *Sweeper) send(ctx context.Context, r claimed, theme giftcard.GiftCardEmailTheme, storefrontURL string) error {
	var d sendDetail
	// The signup's variant, or for a per-product signup the first in-stock one.
	err := s.db.WithContext(ctx).Raw(`
		SELECT p.title, p.handle, v.price, v.currency_code,
		       COALESCE((SELECT string_agg(o.name || ': ' || ov.value, ', ' ORDER BY o.position)
		                   FROM variant_option_values vov
		                   JOIN product_option_values ov ON ov.id = vov.option_value_id
		                   JOIN product_options o ON o.id = ov.option_id
		                  WHERE vov.variant_id = v.id), '') AS option
		  FROM products p
		  JOIN product_variants v ON v.product_id = p.id AND v.deleted_at IS NULL
		 WHERE p.id = ? AND (?::uuid IS NULL OR v.id = ?::uuid)
		 ORDER BY `+product.InStockSQL("v")+` DESC, v.position
		 LIMIT 1`, r.ProductID, r.VariantID, r.VariantID).Scan(&d).Error
	if err != nil {
		return fmt.Errorf("load product: %w", err)
	}
	if d.Title == "" {
		return fmt.Errorf("product %s not found", r.ProductID)
	}

	productURL := ""
	if storefrontURL != "" {
		productURL = strings.TrimRight(storefrontURL, "/") + "/products/" + url.PathEscape(d.Handle)
	}
	data := mailData{
		Title:          d.Title,
		Option:         d.Option,
		Price:          money.Format(d.Price, d.CurrencyCode),
		ProductURL:     productURL,
		Theme:          theme.WithDefaults(),
		HairlineColor:  "#ECEAE3",
		SupportingCopy: "#45433E",
		MutedCopy:      "#7A766E",
		FaintCopy:      "#A09C92",
	}
	var html, text bytes.Buffer
	if err := htmlTpl.Execute(&html, data); err != nil {
		return fmt.Errorf("render html: %w", err)
	}
	if err := textTpl.Execute(&text, data); err != nil {
		return fmt.Errorf("render text: %w", err)
	}

	msg := email.Message{
		To:       r.Email,
		Subject:  Subject(d.Title),
		HTMLBody: html.String(),
		TextBody: text.String(),
		CustomArgs: map[string]string{
			"product": "mark8ly", "kind": "back_in_stock", "tenant_id": r.TenantID.String(),
		},
	}
	email.StoreIdentity(s.from, email.StoreSender{
		Name:         theme.StoreName,
		Slug:         theme.StoreSlug,
		ContactEmail: theme.StoreContactEmail,
	}).Apply(&msg)
	return s.sender.Send(ctx, msg)
}

// Subject is the back-in-stock subject line for a product title.
func Subject(title string) string {
	return strings.Join(strings.Fields(title), " ") + " is back in stock"
}

type mailData struct {
	Title          string
	Option         string
	Price          string
	ProductURL     string
	Theme          giftcard.GiftCardEmailTheme
	HairlineColor  string
	SupportingCopy string
	MutedCopy      string
	FaintCopy      string
}

//go:embed templates/*
var templateFS embed.FS

var (
	htmlTpl = htmltemplate.Must(htmltemplate.ParseFS(templateFS, "templates/back_in_stock.html"))
	textTpl = texttemplate.Must(texttemplate.ParseFS(templateFS, "templates/back_in_stock.txt"))
)
