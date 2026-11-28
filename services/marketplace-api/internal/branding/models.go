// Package branding implements storefront branding customization for B1.
package branding

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// StoreBranding is the GORM model for the store_branding table.
type StoreBranding struct {
	ID                 uuid.UUID      `gorm:"column:id;type:uuid;primaryKey;default:gen_random_uuid()"`
	TenantID           uuid.UUID      `gorm:"column:tenant_id;type:uuid;not null"`
	StoreID            uuid.UUID      `gorm:"column:store_id;type:uuid;not null;uniqueIndex"`
	LogoURL            *string        `gorm:"column:logo_url"`
	FaviconURL         *string        `gorm:"column:favicon_url"`
	Tagline            *string        `gorm:"column:tagline;type:varchar(200)"`
	ColorBackground    string         `gorm:"column:color_background;type:varchar(7);not null;default:'#F7F6F2'"`
	ColorText          string         `gorm:"column:color_text;type:varchar(7);not null;default:'#0E0E0C'"`
	ColorAccent        string         `gorm:"column:color_accent;type:varchar(7);not null;default:'#2D4A2B'"`
	ColorButtonBg      string         `gorm:"column:color_button_bg;type:varchar(7);not null;default:'#0E0E0C'"`
	ColorButtonText    string         `gorm:"column:color_button_text;type:varchar(7);not null;default:'#F7F6F2'"`
	HeadingFont        string         `gorm:"column:heading_font;type:varchar(50);not null;default:'source-serif-4'"`
	BodyFont           string         `gorm:"column:body_font;type:varchar(50);not null;default:'source-sans-3'"`
	LayoutVariant      string         `gorm:"column:layout_variant;type:varchar(30);not null;default:'classic-shop'"`
	HeroImageURL       *string        `gorm:"column:hero_image_url"`
	AnnouncementText   *string        `gorm:"column:announcement_text;type:varchar(300)"`
	AnnouncementLink   *string        `gorm:"column:announcement_link"`
	AnnouncementBg     *string        `gorm:"column:announcement_bg;type:varchar(7)"`
	AnnouncementActive bool           `gorm:"column:announcement_active;not null;default:false"`
	FooterTagline      *string        `gorm:"column:footer_tagline;type:varchar(300)"`
	FooterCopyright    *string        `gorm:"column:footer_copyright;type:varchar(200)"`
	FooterSections     datatypes.JSON `gorm:"column:footer_sections;type:jsonb;not null;default:'[]'::jsonb"`
	HomepageContent    datatypes.JSON `gorm:"column:homepage_content;type:jsonb;not null;default:'{}'::jsonb"`
	SocialInstagram    *string        `gorm:"column:social_instagram;type:varchar(300)"`
	SocialTwitter      *string        `gorm:"column:social_twitter;type:varchar(300)"`
	SocialFacebook     *string        `gorm:"column:social_facebook;type:varchar(300)"`
	SocialTiktok       *string        `gorm:"column:social_tiktok;type:varchar(300)"`
	SocialYoutube      *string        `gorm:"column:social_youtube;type:varchar(300)"`
	CustomCSS          *string        `gorm:"column:custom_css"`
	// No `default:` tag -- see page.Published (#394). The UPDATE path here
	// was already protected with Select("*"); the CREATE path was not, so a
	// merchant turning this off on their FIRST branding save had it silently
	// re-enabled. defaultBranding() supplies the true default in Go.
	ShowPoweredBy bool `gorm:"column:show_powered_by;not null"`
	// SEO + AI SEO
	SeoTitleTemplate      *string `gorm:"column:seo_title_template;type:varchar(200)"`
	SeoDefaultDescription *string `gorm:"column:seo_default_description"`
	SeoOgImageURL         *string `gorm:"column:seo_og_image_url"`
	SeoTwitterHandle      *string `gorm:"column:seo_twitter_handle;type:varchar(100)"`
	SeoGoogleVerification *string `gorm:"column:seo_google_verification;type:varchar(200)"`
	SeoBingVerification   *string `gorm:"column:seo_bing_verification;type:varchar(200)"`
	SeoJsonLd             *string `gorm:"column:seo_json_ld"`
	SeoAiPolicy           string  `gorm:"column:seo_ai_policy;type:varchar(30);not null;default:'allow'"`
	SeoLlmsTxt            *string `gorm:"column:seo_llms_txt"`
	// SupportEmail is the merchant's customer-facing contact address:
	// the Reply-To on store mail (#748) and the mailto link on the
	// closed-store page. Empty means "not set" and both consumers fall
	// back — Reply-To to the platform address, the closed-store link to
	// nothing.
	//
	// A `string`, not a `*string`, unlike the optional text fields above.
	// Pointer-ness on this model tracks column NULLability, not
	// optionality: support_email is NOT NULL DEFAULT '' (migration
	// 000069), and Upsert's Select("*") writes every mapped column, so a
	// nil *string here would send an explicit NULL into a NOT NULL column
	// and fail the whole branding save. "" is both the zero value and a
	// legal one.
	SupportEmail string `gorm:"column:support_email;type:varchar(255);not null"`
	// Product-image watermark. No gorm `default:` tags: Upsert uses Select("*")
	// (see ShowPoweredBy, #394), so defaultBranding() supplies the defaults.
	WatermarkEnabled   bool   `gorm:"column:watermark_enabled;not null"`
	WatermarkMark      string `gorm:"column:watermark_mark;type:varchar(10);not null"`
	WatermarkPlacement string `gorm:"column:watermark_placement;type:varchar(20);not null"`
	WatermarkOpacity   int    `gorm:"column:watermark_opacity;not null"`
	WatermarkSize      string `gorm:"column:watermark_size;type:varchar(10);not null"`
	WatermarkColor     string `gorm:"column:watermark_color;type:varchar(10);not null"`
	WatermarkDirection string `gorm:"column:watermark_direction;type:varchar(12);not null"`

	// Policies
	ReturnPolicy *string   `gorm:"column:return_policy"`
	CreatedAt    time.Time `gorm:"column:created_at;not null;default:now()"`
	UpdatedAt    time.Time `gorm:"column:updated_at;not null;default:now()"`
}

func (StoreBranding) TableName() string { return "store_branding" }

// AllowedFonts is the curated list of permitted font keys.
var AllowedFonts = map[string]bool{
	"source-serif-4":   true,
	"playfair-display": true,
	"lora":             true,
	"inter":            true,
	"source-sans-3":    true,
	"dm-sans":          true,
}

// AllowedLayouts is the permitted set of layout variants.
var AllowedLayouts = map[string]bool{
	"classic-shop": true,
	"editorial":    true,
	"minimal":      true,
	"hero-focus":   true,
}

// Allowed watermark settings.
var (
	WatermarkMarks      = map[string]bool{"logo": true, "name": true}
	WatermarkPlacements = map[string]bool{"top-left": true, "top-right": true, "bottom-left": true, "bottom-right": true, "centre": true, "repeated": true}
	WatermarkSizes      = map[string]bool{"small": true, "medium": true, "large": true}
	WatermarkColors     = map[string]bool{"original": true, "white": true, "dark": true}
	WatermarkDirections = map[string]bool{"diagonal": true, "horizontal": true, "vertical": true}
)

// FooterSection is the parsed shape of an element of the
// footer_sections JSONB column. Use branding.ParseFooterSections to
// decode the raw datatypes.JSON into []FooterSection.
type FooterSection struct {
	Label string           `json:"label"`
	Items []FooterLinkItem `json:"items"`
}

type FooterLinkItem struct {
	Label    string `json:"label"`
	Kind     string `json:"kind"` // "page" or "url"
	PageSlug string `json:"page_slug,omitempty"`
	URL      string `json:"url,omitempty"`
}
