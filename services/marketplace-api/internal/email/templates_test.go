package email_test

import (
	"context"
	"strings"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/email"
	"github.com/mark8ly/marketplace-api/internal/emailtemplates"
)

// sampleVars covers every field any billing template references, so one
// map renders them all. Extra keys are harmless.
func sampleVars() map[string]any {
	return map[string]any{
		"store_id":           "11111111-2222-3333-4444-555555555555",
		"tenant_id":          "66666666-7777-8888-9999-000000000000",
		"store_name":         "Acme Supply Co",
		"day":                5,
		"offset":             "t_minus_7",
		"days_remaining":     7,
		"has_payment_method": false,
		"plan":               "growth",
		"period":             "monthly",
		"promo_code":         "WINBACK20OFF6MONTHS",
		"percent_off":        "20",
		"duration_months":    6,
		"hosted_invoice_url": "https://invoice.stripe.com/i/test",
		"ends_on":            "14 January 2027",
		"order_number":       "ORD-1042",
		"order_total":        "AUD 48.00",
		"order_url":          "https://acme-admin.mark8ly.com/orders/1",
		"change":             "Stripe was connected",
		"changed_by":         "sam@example.com",
		"settings_url":       "https://acme-admin.mark8ly.com/settings/payments",
		"review_url":         "https://acme-admin.mark8ly.com/support/assisted-setup",
		"auto_approve_on":    "8 December 2026",
	}
}

func TestRegisterFallbacks_EveryKeyRenders(t *testing.T) {
	loader := emailtemplates.NewLoader(nil)
	email.RegisterFallbacks(loader)

	keys := email.BillingTemplateKeys()
	if len(keys) != 19 {
		t.Fatalf("BillingTemplateKeys() has %d keys, want 19", len(keys))
	}

	for _, key := range keys {
		t.Run(string(key), func(t *testing.T) {
			r, err := loader.Render(context.Background(), string(key), sampleVars())
			if err != nil {
				t.Fatalf("Render(%s) failed: %v", key, err)
			}
			if strings.TrimSpace(r.Subject) == "" {
				t.Error("empty subject")
			}
			if strings.TrimSpace(r.TextBody) == "" {
				t.Error("empty text body")
			}
			if !strings.Contains(r.HTMLBody, "<!doctype html>") {
				t.Error("html body is not a full document — chrome not applied")
			}
			if strings.Contains(r.HTMLBody, "<!--BODY-->") {
				t.Error("chrome placeholder was not substituted")
			}
			// Every template addresses the merchant by store name.
			if !strings.Contains(r.HTMLBody, "Acme Supply Co") {
				t.Error("html body does not reference store_name")
			}
			// No unresolved template actions should survive rendering.
			if strings.Contains(r.HTMLBody, "{{") || strings.Contains(r.TextBody, "{{") {
				t.Error("unrendered template action left in output")
			}
			// A misspelled field renders as the literal "<no value>" rather
			// than failing, so absence of "{{" is not enough — assert the
			// rendered output does not contain it. html/template escapes the
			// angle brackets, so check both forms.
			for _, body := range []string{r.HTMLBody, r.TextBody, r.Subject} {
				if strings.Contains(body, "<no value>") || strings.Contains(body, "&lt;no value&gt;") {
					t.Errorf("template rendered a missing variable as <no value>: %s", body)
				}
			}
		})
	}
}

func TestRegisterFallbacks_HostedInvoiceURLIsOptional(t *testing.T) {
	loader := emailtemplates.NewLoader(nil)
	email.RegisterFallbacks(loader)

	vars := sampleVars()
	vars["hosted_invoice_url"] = ""

	r, err := loader.Render(context.Background(), string(email.TemplateDunningDay5), vars)
	if err != nil {
		t.Fatalf("Render without invoice url failed: %v", err)
	}
	if strings.Contains(r.HTMLBody, "href=\"\"") {
		t.Error("emitted an empty href instead of omitting the CTA")
	}
}

func TestBillingTemplateKeys_IncludesWinBack(t *testing.T) {
	var found bool
	for _, k := range email.BillingTemplateKeys() {
		if k == email.TemplateWinBack {
			found = true
		}
	}
	if !found {
		t.Error("win_back_day30 missing from the billing catalog")
	}
}

var trialNoPMTemplates = []email.TemplateID{
	email.TemplateTrialNoPMT14, email.TemplateTrialNoPMT7,
	email.TemplateTrialNoPMT3, email.TemplateTrialNoPMT1,
}

func TestTrialNoPMTemplates_LinkToBilling(t *testing.T) {
	loader := emailtemplates.NewLoader(nil)
	email.RegisterFallbacks(loader)
	const url = "https://the-bondi-store-admin.example.test/settings/billing"

	for _, id := range trialNoPMTemplates {
		vars := sampleVars()
		vars["billing_url"] = url
		r, err := loader.Render(context.Background(), string(id), vars)
		if err != nil {
			t.Fatalf("Render(%s): %v", id, err)
		}
		if !strings.Contains(r.HTMLBody, `href="`+url+`"`) {
			t.Errorf("%s: html lacks billing link", id)
		}
		if !strings.Contains(r.TextBody, url) {
			t.Errorf("%s: text lacks billing link", id)
		}
	}
}

func TestTrialNoPMTemplates_OmitCTAWithoutBillingURL(t *testing.T) {
	loader := emailtemplates.NewLoader(nil)
	email.RegisterFallbacks(loader)

	for _, id := range trialNoPMTemplates {
		vars := sampleVars()
		vars["billing_url"] = ""
		r, err := loader.Render(context.Background(), string(id), vars)
		if err != nil {
			t.Fatalf("Render(%s): %v", id, err)
		}
		if strings.Contains(r.HTMLBody, `href=""`) || strings.Contains(r.HTMLBody, "Go to Billing") {
			t.Errorf("%s: emitted a broken or empty CTA", id)
		}
	}
}

func TestTrialStartedBilled_WelcomeLinksInvoiceThenBilling(t *testing.T) {
	loader := emailtemplates.NewLoader(nil)
	email.RegisterFallbacks(loader)
	const invoice = "https://invoice.stripe.example.test/i/abc"
	const billing = "https://the-bondi-store-admin.example.test/settings/billing"

	render := func(invoiceURL, billingURL string) emailtemplates.Rendered {
		vars := sampleVars()
		vars["plan"], vars["period"] = "Studio", "annually"
		vars["invoice_url"], vars["billing_url"] = invoiceURL, billingURL
		r, err := loader.Render(context.Background(), string(email.TemplateTrialStartedBilled), vars)
		if err != nil {
			t.Fatalf("Render: %v", err)
		}
		return r
	}

	r := render(invoice, billing)
	if !strings.Contains(r.HTMLBody, `href="`+invoice+`"`) || !strings.Contains(r.TextBody, "View your invoice: "+invoice) {
		t.Errorf("welcome email must link the invoice")
	}
	if !strings.Contains(r.Subject, "Welcome to the Mark8ly family") || !strings.Contains(r.TextBody, "billed annually") {
		t.Errorf("subject/body do not carry the welcome and period: %q", r.Subject)
	}

	r = render("", billing)
	if !strings.Contains(r.TextBody, billing) {
		t.Errorf("without an invoice URL the email falls back to the billing page")
	}

	r = render("", "")
	if strings.Contains(r.HTMLBody, `href=""`) {
		t.Errorf("emitted an empty CTA")
	}
}

var assistedSetupTemplates = []email.TemplateID{email.TemplateAssistedSetupReviewReady, email.TemplateAssistedSetupAutoApproved}

// Owner review mail is short: at most three sentences, and one CTA to the assisted setup page.
func TestAssistedSetupTemplates_ShortWithReviewLink(t *testing.T) {
	loader := emailtemplates.NewLoader(nil)
	email.RegisterFallbacks(loader)
	for _, id := range assistedSetupTemplates {
		r, err := loader.Render(context.Background(), string(id), sampleVars())
		if err != nil {
			t.Fatalf("Render(%s): %v", id, err)
		}
		if !strings.Contains(r.HTMLBody, `href="https://acme-admin.mark8ly.com/support/assisted-setup"`) {
			t.Errorf("%s: html lacks the assisted setup link", id)
		}
		lines := strings.Split(strings.TrimSpace(r.TextBody), "\n\n")
		body := strings.Join(lines[1:len(lines)-2], " ") // drop the heading, the link and the sign-off
		if n := strings.Count(body, ". ") + strings.Count(body, "? ") + strings.Count(body, "! ") + 1; n > 3 {
			t.Errorf("%s: %d sentences, want at most 3: %q", id, n, body)
		}
		vars := sampleVars()
		vars["review_url"] = ""
		r, err = loader.Render(context.Background(), string(id), vars)
		if err != nil {
			t.Fatalf("Render(%s): %v", id, err)
		}
		if strings.Contains(r.HTMLBody, `href=""`) {
			t.Errorf("%s: emitted an empty CTA", id)
		}
	}
}
