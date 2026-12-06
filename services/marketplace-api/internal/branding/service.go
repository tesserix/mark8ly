package branding

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

// ServiceConfig groups dependencies for the branding service.
type ServiceConfig struct {
	DB     *gorm.DB
	Repo   Repository
	Logger *slog.Logger
}

// Service implements branding CRUD with validation.
type Service struct {
	db     *gorm.DB
	repo   Repository
	logger *slog.Logger
}

// NewService constructs a branding Service.
func NewService(cfg ServiceConfig) *Service {
	return &Service{
		db:     cfg.DB,
		repo:   cfg.Repo,
		logger: cfg.Logger,
	}
}

// Get returns the branding for a store, or defaults if none exists.
func (s *Service) Get(ctx context.Context, storeID uuid.UUID) (*StoreBranding, error) {
	b, err := s.repo.GetByStoreID(ctx, s.db, storeID)
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			return defaultBranding(storeID), nil
		}
		return nil, err
	}
	return b, nil
}

// GetByStoreSlug returns branding for a store looked up by slug.
// The caller must resolve slug → storeID before calling this.
func (s *Service) GetByStoreID(ctx context.Context, storeID uuid.UUID) (*StoreBranding, error) {
	return s.Get(ctx, storeID)
}

// UpdateInput holds the fields that can be set on a branding update.
type UpdateInput struct {
	TenantID              uuid.UUID
	StoreID               uuid.UUID
	LogoURL               *string
	FaviconURL            *string
	Tagline               *string
	ColorBackground       *string
	ColorText             *string
	ColorAccent           *string
	ColorButtonBg         *string
	ColorButtonText       *string
	HeadingFont           *string
	BodyFont              *string
	LayoutVariant         *string
	HeroImageURL          *string
	AnnouncementText      *string
	AnnouncementLink      *string
	AnnouncementBg        *string
	AnnouncementActive    *bool
	FooterTagline         *string
	FooterCopyright       *string
	FooterSections        *[]FooterSection
	HomepageContent       *json.RawMessage // nil = leave unchanged; non-nil (even empty) = write this blob
	SocialInstagram       *string
	SocialTwitter         *string
	SocialFacebook        *string
	SocialTiktok          *string
	SocialYoutube         *string
	CustomCSS             *string
	ShowPoweredBy         *bool
	SeoTitleTemplate      *string
	SeoDefaultDescription *string
	SeoOgImageURL         *string
	SeoTwitterHandle      *string
	SeoGoogleVerification *string
	SeoBingVerification   *string
	SeoJsonLd             *string
	SeoAiPolicy           *string
	SeoLlmsTxt            *string
	ReturnPolicy          *string
	// SupportEmail: nil = leave unchanged; non-nil = write this value,
	// where "" (or whitespace) clears it.
	SupportEmail *string

	WatermarkEnabled   *bool
	WatermarkMark      *string
	WatermarkPlacement *string
	WatermarkSize      *string
	WatermarkOpacity   *int
	WatermarkColor     *string
	WatermarkDirection *string
}

// Update validates and persists branding changes.
func (s *Service) Update(ctx context.Context, in UpdateInput) (*StoreBranding, error) {
	existing, err := s.repo.GetByStoreID(ctx, s.db, in.StoreID)
	if err != nil && !errors.Is(err, apperrors.ErrNotFound) {
		return nil, err
	}

	b := defaultBranding(in.StoreID)
	if existing != nil {
		b = existing
	}
	b.TenantID = in.TenantID

	// Apply optional fields.
	if in.LogoURL != nil {
		b.LogoURL = in.LogoURL
	}
	if in.FaviconURL != nil {
		b.FaviconURL = in.FaviconURL
	}
	if in.Tagline != nil {
		b.Tagline = in.Tagline
	}
	if in.ColorBackground != nil {
		if !isValidHex(*in.ColorBackground) {
			return nil, apperrors.ValidationFailed("color_background", "invalid hex color")
		}
		b.ColorBackground = *in.ColorBackground
	}
	if in.ColorText != nil {
		if !isValidHex(*in.ColorText) {
			return nil, apperrors.ValidationFailed("color_text", "invalid hex color")
		}
		b.ColorText = *in.ColorText
	}
	if in.ColorAccent != nil {
		if !isValidHex(*in.ColorAccent) {
			return nil, apperrors.ValidationFailed("color_accent", "invalid hex color")
		}
		b.ColorAccent = *in.ColorAccent
	}
	if in.ColorButtonBg != nil {
		if !isValidHex(*in.ColorButtonBg) {
			return nil, apperrors.ValidationFailed("color_button_bg", "invalid hex color")
		}
		b.ColorButtonBg = *in.ColorButtonBg
	}
	if in.ColorButtonText != nil {
		if !isValidHex(*in.ColorButtonText) {
			return nil, apperrors.ValidationFailed("color_button_text", "invalid hex color")
		}
		b.ColorButtonText = *in.ColorButtonText
	}
	if in.HeadingFont != nil {
		if !AllowedFonts[*in.HeadingFont] {
			return nil, apperrors.ValidationFailed("heading_font", "font not in allowed list")
		}
		b.HeadingFont = *in.HeadingFont
	}
	if in.BodyFont != nil {
		if !AllowedFonts[*in.BodyFont] {
			return nil, apperrors.ValidationFailed("body_font", "font not in allowed list")
		}
		b.BodyFont = *in.BodyFont
	}
	if in.LayoutVariant != nil {
		if !AllowedLayouts[*in.LayoutVariant] {
			return nil, apperrors.ValidationFailed("layout_variant", "layout not in allowed list")
		}
		b.LayoutVariant = *in.LayoutVariant
	}
	if in.HeroImageURL != nil {
		b.HeroImageURL = in.HeroImageURL
	}
	if in.AnnouncementText != nil {
		b.AnnouncementText = in.AnnouncementText
	}
	if in.AnnouncementLink != nil {
		b.AnnouncementLink = in.AnnouncementLink
	}
	if in.AnnouncementBg != nil {
		if !isValidHex(*in.AnnouncementBg) {
			return nil, apperrors.ValidationFailed("announcement_bg", "invalid hex color")
		}
		b.AnnouncementBg = in.AnnouncementBg
	}
	if in.AnnouncementActive != nil {
		b.AnnouncementActive = *in.AnnouncementActive
	}
	if in.FooterTagline != nil {
		b.FooterTagline = in.FooterTagline
	}
	if in.FooterCopyright != nil {
		b.FooterCopyright = in.FooterCopyright
	}
	if in.FooterSections != nil {
		if err := ValidateFooterSections(*in.FooterSections); err != nil {
			return nil, err
		}
		encoded, err := EncodeFooterSections(*in.FooterSections)
		if err != nil {
			return nil, err
		}
		b.FooterSections = encoded
	}
	if in.HomepageContent != nil {
		if err := ValidateHomepageContent(*in.HomepageContent); err != nil {
			return nil, apperrors.ValidationFailed("homepage_content", err.Error())
		}
		// Persist the raw JSON bytes verbatim. Default to "{}" if caller
		// passed an empty slice.
		raw := *in.HomepageContent
		if len(raw) == 0 {
			raw = json.RawMessage(`{}`)
		}
		b.HomepageContent = datatypes.JSON(raw)
	}
	if err := validateSocialURL("social_instagram", in.SocialInstagram); err != nil {
		return nil, err
	}
	if err := validateSocialURL("social_twitter", in.SocialTwitter); err != nil {
		return nil, err
	}
	if err := validateSocialURL("social_facebook", in.SocialFacebook); err != nil {
		return nil, err
	}
	if err := validateSocialURL("social_tiktok", in.SocialTiktok); err != nil {
		return nil, err
	}
	if err := validateSocialURL("social_youtube", in.SocialYoutube); err != nil {
		return nil, err
	}
	if in.SocialInstagram != nil {
		b.SocialInstagram = in.SocialInstagram
	}
	if in.SocialTwitter != nil {
		b.SocialTwitter = in.SocialTwitter
	}
	if in.SocialFacebook != nil {
		b.SocialFacebook = in.SocialFacebook
	}
	if in.SocialTiktok != nil {
		b.SocialTiktok = in.SocialTiktok
	}
	if in.SocialYoutube != nil {
		b.SocialYoutube = in.SocialYoutube
	}
	if in.CustomCSS != nil {
		sanitized := SanitizeCSS(*in.CustomCSS)
		b.CustomCSS = &sanitized
	}
	if in.ShowPoweredBy != nil {
		b.ShowPoweredBy = *in.ShowPoweredBy
	}

	// SEO + AI SEO fields.
	if in.SeoTitleTemplate != nil {
		b.SeoTitleTemplate = in.SeoTitleTemplate
	}
	if in.SeoDefaultDescription != nil {
		b.SeoDefaultDescription = in.SeoDefaultDescription
	}
	if in.SeoOgImageURL != nil {
		b.SeoOgImageURL = in.SeoOgImageURL
	}
	if in.SeoTwitterHandle != nil {
		b.SeoTwitterHandle = in.SeoTwitterHandle
	}
	if in.SeoGoogleVerification != nil {
		b.SeoGoogleVerification = in.SeoGoogleVerification
	}
	if in.SeoBingVerification != nil {
		b.SeoBingVerification = in.SeoBingVerification
	}
	if in.SeoJsonLd != nil {
		b.SeoJsonLd = in.SeoJsonLd
	}
	if in.SeoAiPolicy != nil {
		switch *in.SeoAiPolicy {
		case "allow", "deny", "training-only-denied":
			b.SeoAiPolicy = *in.SeoAiPolicy
		default:
			return nil, apperrors.ValidationFailed("seo_ai_policy", "must be allow, deny, or training-only-denied")
		}
	}
	if in.SeoLlmsTxt != nil {
		b.SeoLlmsTxt = in.SeoLlmsTxt
	}

	// Contact. Guarded on nil, like every other optional field: a PUT that
	// omits support_email must leave the merchant's address alone. The
	// admin form sends only the keys it changed, so most saves omit it.
	if in.SupportEmail != nil {
		normalised, err := normaliseSupportEmail(*in.SupportEmail)
		if err != nil {
			return nil, err
		}
		b.SupportEmail = normalised
	}

	// Watermark.
	if in.WatermarkEnabled != nil {
		b.WatermarkEnabled = *in.WatermarkEnabled
	}
	if in.WatermarkMark != nil {
		if !WatermarkMarks[*in.WatermarkMark] {
			return nil, apperrors.ValidationFailed("watermark_mark", "must be logo or name")
		}
		b.WatermarkMark = *in.WatermarkMark
	}
	if in.WatermarkPlacement != nil {
		if !WatermarkPlacements[*in.WatermarkPlacement] {
			return nil, apperrors.ValidationFailed("watermark_placement", "must be top-left, top-right, bottom-left, bottom-right, centre or repeated")
		}
		b.WatermarkPlacement = *in.WatermarkPlacement
	}
	if in.WatermarkSize != nil {
		if !WatermarkSizes[*in.WatermarkSize] {
			return nil, apperrors.ValidationFailed("watermark_size", "must be small, medium or large")
		}
		b.WatermarkSize = *in.WatermarkSize
	}
	if in.WatermarkOpacity != nil {
		if *in.WatermarkOpacity < 10 || *in.WatermarkOpacity > 60 {
			return nil, apperrors.ValidationFailed("watermark_opacity", "must be between 10 and 60")
		}
		b.WatermarkOpacity = *in.WatermarkOpacity
	}
	if in.WatermarkColor != nil {
		if !WatermarkColors[*in.WatermarkColor] {
			return nil, apperrors.ValidationFailed("watermark_color", "must be original, white or dark")
		}
		b.WatermarkColor = *in.WatermarkColor
	}
	if in.WatermarkDirection != nil {
		if !WatermarkDirections[*in.WatermarkDirection] {
			return nil, apperrors.ValidationFailed("watermark_direction", "must be diagonal, horizontal or vertical")
		}
		b.WatermarkDirection = *in.WatermarkDirection
	}

	// Policies.
	if in.ReturnPolicy != nil {
		trimmed := strings.TrimSpace(*in.ReturnPolicy)
		if trimmed == "" {
			b.ReturnPolicy = nil
		} else {
			b.ReturnPolicy = &trimmed
		}
	}

	// WCAG AA contrast validation.
	if err := validateContrast(b); err != nil {
		return nil, err
	}

	if err := s.repo.Upsert(ctx, s.db, b); err != nil {
		return nil, err
	}
	return b, nil
}

func defaultBranding(storeID uuid.UUID) *StoreBranding {
	return &StoreBranding{
		StoreID:         storeID,
		ColorBackground: "#F7F6F2",
		ColorText:       "#0E0E0C",
		ColorAccent:     "#2D4A2B",
		ColorButtonBg:   "#0E0E0C",
		ColorButtonText: "#F7F6F2",
		HeadingFont:     "source-serif-4",
		BodyFont:        "source-sans-3",
		LayoutVariant:   "classic-shop",
		ShowPoweredBy:   true,

		WatermarkMark:      "logo",
		WatermarkPlacement: "bottom-right",
		WatermarkOpacity:   30,
		WatermarkSize:      "medium",
		WatermarkColor:     "original",
		WatermarkDirection: "diagonal",
	}
}

// --- Contrast validation (WCAG AA) ---

func validateContrast(b *StoreBranding) error {
	// Text on background: >= 4.5:1
	if ratio := contrastRatio(b.ColorText, b.ColorBackground); ratio < 4.5 {
		return apperrors.ValidationFailed("color_text",
			fmt.Sprintf("text/background contrast ratio %.1f:1 is below WCAG AA minimum 4.5:1", ratio))
	}
	// Button text on button background: >= 4.5:1
	if ratio := contrastRatio(b.ColorButtonText, b.ColorButtonBg); ratio < 4.5 {
		return apperrors.ValidationFailed("color_button_text",
			fmt.Sprintf("button text/background contrast ratio %.1f:1 is below WCAG AA minimum 4.5:1", ratio))
	}
	// Accent on background: >= 3:1
	if ratio := contrastRatio(b.ColorAccent, b.ColorBackground); ratio < 3.0 {
		return apperrors.ValidationFailed("color_accent",
			fmt.Sprintf("accent/background contrast ratio %.1f:1 is below WCAG AA minimum 3:1", ratio))
	}
	return nil
}

// contrastRatio calculates the WCAG 2.x contrast ratio between two hex colors.
func contrastRatio(hex1, hex2 string) float64 {
	l1 := relativeLuminance(hex1)
	l2 := relativeLuminance(hex2)
	lighter := math.Max(l1, l2)
	darker := math.Min(l1, l2)
	return (lighter + 0.05) / (darker + 0.05)
}

func relativeLuminance(hex string) float64 {
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) != 6 {
		return 0
	}
	r, _ := strconv.ParseInt(hex[0:2], 16, 64)
	g, _ := strconv.ParseInt(hex[2:4], 16, 64)
	b, _ := strconv.ParseInt(hex[4:6], 16, 64)

	rs := linearize(float64(r) / 255.0)
	gs := linearize(float64(g) / 255.0)
	bs := linearize(float64(b) / 255.0)

	return 0.2126*rs + 0.7152*gs + 0.0722*bs
}

func linearize(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

var hexColorRE = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

func isValidHex(s string) bool {
	return hexColorRE.MatchString(s)
}

func validateSocialURL(field string, v *string) error {
	if v == nil {
		return nil
	}
	s := strings.TrimSpace(*v)
	if s == "" {
		return nil // empty is allowed — user clearing the field
	}
	if !IsSafeURL(s) {
		return apperrors.ValidationFailed(field, "unsafe URL scheme")
	}
	return nil
}

// --- Custom CSS sanitization (Enterprise) ---

var unsafeCSSPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)@import\b`),
	regexp.MustCompile(`(?i)expression\s*\(`),
	regexp.MustCompile(`(?i)javascript\s*:`),
	regexp.MustCompile(`(?i)behavior\s*:`),
}

// externalURLPattern matches url() with any http/https URL.
var externalURLPattern = regexp.MustCompile(`(?i)url\s*\(\s*['"]?https?://[^\s)'"]+`)

// gcsURLPattern matches url()s on our media hosts: GCS, and the prod and dev
// CDNs that front the bucket on AWS. The host must end at a slash, so
// cdn.mark8ly.com.evil.com does not pass.
var gcsURLPattern = regexp.MustCompile(`(?i)^url\s*\(\s*['"]?https?://(storage\.googleapis\.com|cdn\.(dev\.)?mark8ly\.com)/`)

// SanitizeCSS strips dangerous patterns from custom CSS input.
func SanitizeCSS(css string) string {
	for _, p := range unsafeCSSPatterns {
		css = p.ReplaceAllString(css, "/* removed */")
	}
	// Replace external URLs but preserve GCS URLs.
	css = externalURLPattern.ReplaceAllStringFunc(css, func(match string) string {
		if gcsURLPattern.MatchString(match) {
			return match
		}
		return "/* removed: external url */"
	})
	return css
}
