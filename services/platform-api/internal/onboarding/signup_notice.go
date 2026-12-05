package onboarding

import "time"

// SignupNoticeOutboxKind is the operator signup notice, delivered to Slack. The
// value predates the move off Rocket.Chat; it stays so queued rows still drain.
const SignupNoticeOutboxKind = "rocketchat.onboarding_completed"

type signupNotification struct {
	TenantID       string    `json:"tenant_id"`
	StoreID        string    `json:"store_id"`
	OwnerName      string    `json:"owner_name"`
	OwnerEmail     string    `json:"owner_email"`
	BusinessName   string    `json:"business_name"`
	Slug           string    `json:"slug"`
	Country        string    `json:"country"`
	Currency       string    `json:"currency"`
	Timezone       string    `json:"timezone"`
	SignedUpAt     time.Time `json:"signed_up_at"`
	Classification string    `json:"classification"`
	AdminURL       string    `json:"admin_url"`
	StorefrontURL  string    `json:"storefront_url"`
}
