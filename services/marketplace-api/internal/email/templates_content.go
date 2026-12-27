package email

// templates_content.go — embedded fallback copy for the twelve billing
// templates (#381).
//
// These are FALLBACKS. The authoritative copy, once an operator writes one,
// is the published row in email_templates; the loader prefers it and only
// reaches for these when the row is absent, draft, or the DB is unreachable.
// Keep them plain and provider-agnostic: no external images, no web fonts,
// table-based layout, inline styles only.
//
// Brand: paper (#F7F6F2) page, white card, ink (#0E0E0C) text, moss
// (#2D4A2B) for the single call to action. One accent, no decoration.

// chromeHTML wraps every fragment. <!--BODY--> is substituted at
// registration time; it is deliberately an HTML comment rather than a
// template action so the chrome itself is never parsed as a template.
const chromeHTML = `<!doctype html>
<html>
<body style="margin:0;padding:0;background:#F7F6F2;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#F7F6F2;">
<tr><td align="center" style="padding:40px 16px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:560px;background:#FFFFFF;border-radius:6px;">
<tr><td style="padding:40px;font-family:'Source Sans 3',-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;font-size:16px;line-height:1.6;color:#0E0E0C;">
<!--BODY-->
<hr style="border:none;border-top:1px solid #E4E2DC;margin:32px 0 16px;">
<p style="font-size:12px;line-height:1.5;color:#6B6A64;margin:0;">Mark8ly · You are receiving this because you run a store on Mark8ly.</p>
</td></tr></table>
</td></tr></table>
</body>
</html>`

// h1 is the shared editorial headline style — Source Serif 4, per the
// brand direction that the serif carries the brand.
const h1 = `style="font-family:'Source Serif 4',Georgia,serif;font-size:26px;line-height:1.25;font-weight:600;margin:0 0 20px;"`

// cta renders the single moss button. Guarded by {{if}} at each call site
// so a missing URL omits the button rather than emitting an empty href.
const ctaOpen = `<p style="margin:28px 0 0;"><a href="`
const ctaMid = `" style="display:inline-block;background:#2D4A2B;color:#FFFFFF;text-decoration:none;padding:12px 22px;border-radius:6px;font-weight:600;">`
const ctaClose = `</a></p>`

// --- subjects -------------------------------------------------------

var billingSubjects = map[TemplateID]string{
	TemplateDunningDay5:           `We could not process your payment for {{.store_name}}`,
	TemplateDunningDay7:           `Action needed to keep {{.store_name}} open`,
	TemplatePaymentActionReminder: `Confirm your payment for {{.store_name}}`,
	TemplateTrialNoPMT14:          `Two weeks left in your {{.store_name}} free period`,
	TemplateTrialNoPMT7:           `One week left — set up payment for {{.store_name}}`,
	TemplateTrialNoPMT3:           `3 days left — {{.store_name}} will turn read-only`,
	TemplateTrialNoPMT1:           `Tomorrow {{.store_name}} turns read-only without a payment method`,
	TemplateTrialHasPMT1:          `Your {{.plan}} plan for {{.store_name}} starts tomorrow`,
	TemplateTrialStartedBilled:    `Welcome to the Mark8ly family — {{.store_name}} is on the {{.plan}} plan`,
	TemplateTrialExpired:          `{{.store_name}} is now read-only until payment is set up`,
	TemplateWinBack:               `Come back to Mark8ly — {{.percent_off}}% off for {{.duration_months}} months`,
	TemplateWinBackNoOffer:        `Your {{.store_name}} store is still here`,

	TemplateMigrationFastPathApproved: `Your migration request for {{.store_name}} is approved`,
	TemplateMigrationFastPathRejected: `We could not approve the migration request for {{.store_name}}`,

	TemplateSubscriptionCancelled:  `Your {{.store_name}} plan is cancelled{{if .ends_on}} from {{.ends_on}}{{end}}`,
	TemplateNewOrder:               `New order {{.order_number}} on {{.store_name}}`,
	TemplatePaymentSettingsChanged: `Payment settings changed on {{.store_name}}`,

	TemplateAssistedSetupReviewReady:  `{{.store_name}} is ready for your review`,
	TemplateAssistedSetupAutoApproved: `We approved the setup of {{.store_name}}`,
	TemplateAISetupReadyToCheck:       `Your products for {{.store_name}} are ready to check`,
	TemplateAISetupDone:               `{{.store_name}} is set up`,
	TemplateAISetupLink:               `Set up {{.store_name}} from your files`,
}

// --- HTML fragments -------------------------------------------------

var billingHTMLFragments = map[TemplateID]string{
	TemplateDunningDay5: `<h1 ` + h1 + `>Your payment did not go through</h1>
<p>We tried to charge the card on file for <strong>{{.store_name}}</strong> and it was declined. Your store is still open.</p>
<p>Updating your payment method now avoids any interruption.</p>
{{if .hosted_invoice_url}}` + ctaOpen + `{{.hosted_invoice_url}}` + ctaMid + `Complete your payment` + ctaClose + `{{else}}<p>Open your Mark8ly billing settings to update your card.</p>{{end}}`,

	TemplateDunningDay7: `<h1 ` + h1 + `>Action needed to keep {{.store_name}} open</h1>
<p>It has been {{.day}} days since your payment failed. If it stays unpaid, <strong>{{.store_name}}</strong> will be suspended and your storefront will stop serving customers.</p>
<p>This is reversible right up until suspension.</p>
{{if .hosted_invoice_url}}` + ctaOpen + `{{.hosted_invoice_url}}` + ctaMid + `Pay now` + ctaClose + `{{else}}<p>Open your Mark8ly billing settings to update your card.</p>{{end}}`,

	TemplatePaymentActionReminder: `<h1 ` + h1 + `>One step left to confirm your payment</h1>
<p>Your bank asked for extra confirmation before charging the card for <strong>{{.store_name}}</strong>. Until you approve it, the payment is not complete.</p>
{{if .hosted_invoice_url}}` + ctaOpen + `{{.hosted_invoice_url}}` + ctaMid + `Confirm payment` + ctaClose + `{{else}}<p>Open your Mark8ly billing settings to finish confirming.</p>{{end}}`,

	TemplateTrialNoPMT14: `<h1 ` + h1 + `>Two weeks left in your free period</h1>
<p><strong>{{.store_name}}</strong> has {{.days_remaining}} days left before Mark8ly billing begins. There is no payment method on file yet.</p>
<p>Add one any time before then — you choose monthly or annual billing. Nothing is charged until the free period ends, and your store keeps trading as usual.</p>
{{if .billing_url}}` + ctaOpen + `{{.billing_url}}` + ctaMid + `Set up payment` + ctaClose + `{{end}}
<p>Need help or a little more time? Contact Mark8ly support and we will sort it out.</p>`,

	TemplateTrialNoPMT7: `<h1 ` + h1 + `>One week left — please set up payment</h1>
<p><strong>{{.store_name}}</strong> has {{.days_remaining}} days of free period remaining and still no payment method on file.</p>
<p>To avoid any disruption to your business, add a payment method now. Billing is monthly or annual, as you prefer.</p>
{{if .billing_url}}` + ctaOpen + `{{.billing_url}}` + ctaMid + `Set up payment` + ctaClose + `{{end}}
<p>Need help or a little more time? Contact Mark8ly support and we will sort it out.</p>`,

	TemplateTrialNoPMT3: `<h1 ` + h1 + `>3 days left — your store will turn read-only</h1>
<p>In {{.days_remaining}} days the free period for <strong>{{.store_name}}</strong> ends. Without a payment method your admin becomes read-only and customers will not be able to place orders until payment is set up.</p>
<p>It takes a minute, and everything lifts automatically once it is done.</p>
{{if .billing_url}}` + ctaOpen + `{{.billing_url}}` + ctaMid + `Set up payment` + ctaClose + `{{end}}
<p>Need help or a little more time? Contact Mark8ly support and we will sort it out.</p>`,

	TemplateTrialNoPMT1: `<h1 ` + h1 + `>Tomorrow your store turns read-only</h1>
<p>The free period for <strong>{{.store_name}}</strong> ends tomorrow. With no payment method on file your admin becomes read-only and customers can browse and fill their carts but cannot check out.</p>
<p>Nothing is deleted. Add a payment method and everything resumes straight away.</p>
{{if .billing_url}}` + ctaOpen + `{{.billing_url}}` + ctaMid + `Set up payment` + ctaClose + `{{end}}
<p>Need help or a little more time? Contact Mark8ly support and we will sort it out.</p>`,

	TemplateTrialHasPMT1: `<h1 ` + h1 + `>Your {{.plan}} plan starts tomorrow</h1>
<p>The free trial for <strong>{{.store_name}}</strong> ends tomorrow, and your <strong>{{.plan}}</strong> plan begins. We will charge the card on file — nothing for you to do.</p>
<p>If you would rather change plan, you can do that before the charge.</p>`,

	TemplateTrialStartedBilled: `<h1 ` + h1 + `>Welcome to the Mark8ly family</h1>
<p>Thank you — payment for <strong>{{.store_name}}</strong> went through and your <strong>{{.plan}}</strong> plan is active, billed {{.period}}. Everything is switched back on and your store is open for business.</p>
{{if .invoice_url}}` + ctaOpen + `{{.invoice_url}}` + ctaMid + `View your invoice` + ctaClose + `{{else if .billing_url}}<p>Your receipt is in your billing settings.</p>{{end}}
<p>We are glad to have you with us.</p>`,

	TemplateTrialExpired: `<h1 ` + h1 + `>Your store is now read-only</h1>
<p>The free period for <strong>{{.store_name}}</strong> has ended and no payment method was added. You can still sign in and view your orders, products and customers, but changes are paused and customers cannot place orders.</p>
<p>Nothing has been deleted. Set up payment and the store resumes immediately — no further steps.</p>
{{if .billing_url}}` + ctaOpen + `{{.billing_url}}` + ctaMid + `Set up payment` + ctaClose + `{{end}}
<p>Need help or a little more time? Contact Mark8ly support and we will sort it out.</p>`,

	// The discount sentence names {{.promo_code}}, so this fragment cannot
	// render a credible offer without one — the cron only reaches this key
	// when it holds a code that validated. Its numbers come from the promo
	// row too, so a console edit to the discount cannot leave the email
	// quoting a stale one.
	//
	// It now names where the code goes. It deliberately did not until #770,
	// because POST /admin/stores/:storeId/subscription/apply-promo had no
	// caller in apps/ — there was no field in the merchant admin that
	// redeemed a promo code, so naming a screen would have been the same
	// class of untrue statement this template was fixed to stop making.
	// apps/admin/app/(admin)/settings/billing/PromoCodeCard.tsx is that
	// field. If it is ever removed, this sentence goes with it.
	//
	// Billing settings is reachable in the state this email finds the
	// merchant in: they are a month past expiry, and readonly.DefaultAllowlist
	// lets POST /subscription/* through in every read-only state.
	TemplateWinBack: `<h1 ` + h1 + `>Your store is still here</h1>
<p><strong>{{.store_name}}</strong> has been closed for a month. Everything — products, orders, settings — is exactly as you left it.</p>
<p>If you want to pick it back up, use the code <strong>{{.promo_code}}</strong> when you reopen your store and we will take <strong>{{.percent_off}}% off your first {{.duration_months}} months</strong>.</p>
<p>Enter it under Promo code in your Mark8ly billing settings.</p>`,

	// The offer-less variant. It carries no number and names no code,
	// because when this key is chosen there is nothing to name. What is
	// left is still worth sending: a merchant a month past expiry does not
	// know their catalogue survived.
	TemplateWinBackNoOffer: `<h1 ` + h1 + `>Your store is still here</h1>
<p><strong>{{.store_name}}</strong> has been closed for a month. Everything — products, orders, settings — is exactly as you left it.</p>
<p>Nothing has been deleted. Whenever you want to reopen it, add a payment method and choose a plan in your Mark8ly billing settings — the storefront comes back straight away.</p>`,

	TemplateMigrationFastPathApproved: `<h1 ` + h1 + `>Your migration request is approved</h1>
<p>We reviewed the evidence you sent for <strong>{{.store_name}}</strong> and approved your migration request. Nothing further is needed from you.</p>
<p>You can see the current state of your plan any time in your Mark8ly billing settings.</p>`,

	TemplateMigrationFastPathRejected: `<h1 ` + h1 + `>We could not approve your migration request</h1>
<p>We reviewed the evidence you sent for <strong>{{.store_name}}</strong> and were not able to approve the migration request this time.</p>
<p>Your store is unaffected — this changes nothing about your current plan, and you can submit a new request with different evidence.</p>
<p>If you would like to know more about this decision, reply to this email and our team will go through it with you.</p>`,

	TemplateSubscriptionCancelled: `<h1 ` + h1 + `>Your plan is cancelled</h1>
<p>We have cancelled the plan for <strong>{{.store_name}}</strong>, as you asked.{{if .ends_on}} Your store stays open until <strong>{{.ends_on}}</strong>, and you will not be charged again.{{else}} You will not be charged again.{{end}}</p>
<p>Changed your mind? Undo the cancellation in your Mark8ly billing settings before then and nothing changes.</p>`,

	TemplateNewOrder: `<h1 ` + h1 + `>You have a new order</h1>
<p><strong>{{.store_name}}</strong> received order <strong>{{.order_number}}</strong>{{if .order_total}} for <strong>{{.order_total}}</strong>{{end}}.</p>
<p>Open it to pack and ship it.</p>
{{if .order_url}}` + ctaOpen + `{{.order_url}}` + ctaMid + `View the order` + ctaClose + `{{end}}`,

	TemplatePaymentSettingsChanged: `<h1 ` + h1 + `>Your payment settings changed</h1>
<p>{{.change}} on <strong>{{.store_name}}</strong>{{if .changed_by}} by {{.changed_by}}{{end}}.</p>
<p>This decides where your customers' payments go. If you did not expect it, check Settings → Payments and your team list now.</p>
{{if .settings_url}}` + ctaOpen + `{{.settings_url}}` + ctaMid + `Review payment settings` + ctaClose + `{{end}}`,

	TemplateAssistedSetupReviewReady: `<h1 ` + h1 + `>Your store is ready for review</h1>
<p>We have finished setting up <strong>{{.store_name}}</strong>. Approve it, or tell us what to change. If we do not hear from you by {{.auto_approve_on}}, we approve it for you.</p>
{{if .review_url}}` + ctaOpen + `{{.review_url}}` + ctaMid + `Review your store` + ctaClose + `{{end}}`,
	TemplateAISetupReadyToCheck: `<h1 ` + h1 + `>Your products are ready to check</h1>
<p>We have read your files for <strong>{{.store_name}}</strong>. Check the products, fix anything we flagged, then create your store. Nothing is added to your store until you do.</p>
{{if .review_url}}` + ctaOpen + `{{.review_url}}` + ctaMid + `Check your products` + ctaClose + `{{end}}`,
	TemplateAISetupDone: `<h1 ` + h1 + `>Your store is set up</h1>
<p>We have added your products, categories and stock to <strong>{{.store_name}}</strong>. Products keep the status they had in your file, so check them before you open for orders.</p>
{{if .review_url}}` + ctaOpen + `{{.review_url}}` + ctaMid + `See what we added` + ctaClose + `{{end}}`,

	TemplateAISetupLink: `<h1 ` + h1 + `>Set up your store from your files</h1>
<p>Open this link on a computer to bring your products and photos into <strong>{{.store_name}}</strong> from a spreadsheet or another shop's export. Nothing is added until you check it and press Create.</p>
{{if .review_url}}` + ctaOpen + `{{.review_url}}` + ctaMid + `Set up from my files` + ctaClose + `{{end}}`,

	TemplateAssistedSetupAutoApproved: `<h1 ` + h1 + `>We approved your setup automatically</h1>
<p>The setup of <strong>{{.store_name}}</strong> waited 7 days for your review, so we approved it. Our team no longer has access to your files, and support can help with any change.</p>
{{if .review_url}}` + ctaOpen + `{{.review_url}}` + ctaMid + `View assisted setup` + ctaClose + `{{end}}`,
}

// --- text fragments -------------------------------------------------

var billingTextFragments = map[TemplateID]string{
	TemplateDunningDay5: `Your payment did not go through

We tried to charge the card on file for {{.store_name}} and it was declined. Your store is still open.

Updating your payment method now avoids any interruption.
{{if .hosted_invoice_url}}
Complete your payment: {{.hosted_invoice_url}}
{{else}}
Open your Mark8ly billing settings to update your card.
{{end}}
Mark8ly`,

	TemplateDunningDay7: `Action needed to keep {{.store_name}} open

It has been {{.day}} days since your payment failed. If it stays unpaid, {{.store_name}} will be suspended and your storefront will stop serving customers.

This is reversible right up until suspension.
{{if .hosted_invoice_url}}
Pay now: {{.hosted_invoice_url}}
{{else}}
Open your Mark8ly billing settings to update your card.
{{end}}
Mark8ly`,

	TemplatePaymentActionReminder: `One step left to confirm your payment

Your bank asked for extra confirmation before charging the card for {{.store_name}}. Until you approve it, the payment is not complete.
{{if .hosted_invoice_url}}
Confirm payment: {{.hosted_invoice_url}}
{{else}}
Open your Mark8ly billing settings to finish confirming.
{{end}}
Mark8ly`,

	TemplateTrialNoPMT14: `Two weeks left in your free period

{{.store_name}} has {{.days_remaining}} days left before Mark8ly billing begins. There is no payment method on file yet.

Add one any time before then — you choose monthly or annual billing. Nothing is charged until the free period ends, and your store keeps trading as usual.
{{if .billing_url}}
Set up payment: {{.billing_url}}
{{end}}
Need help or a little more time? Contact Mark8ly support and we will sort it out.

Mark8ly`,

	TemplateTrialNoPMT7: `One week left — please set up payment

{{.store_name}} has {{.days_remaining}} days of free period remaining and still no payment method on file.

To avoid any disruption to your business, add a payment method now. Billing is monthly or annual, as you prefer.
{{if .billing_url}}
Set up payment: {{.billing_url}}
{{end}}
Need help or a little more time? Contact Mark8ly support and we will sort it out.

Mark8ly`,

	TemplateTrialNoPMT3: `3 days left — your store will turn read-only

In {{.days_remaining}} days the free period for {{.store_name}} ends. Without a payment method your admin becomes read-only and customers will not be able to place orders until payment is set up.

It takes a minute, and everything lifts automatically once it is done.
{{if .billing_url}}
Set up payment: {{.billing_url}}
{{end}}
Need help or a little more time? Contact Mark8ly support and we will sort it out.

Mark8ly`,

	TemplateTrialNoPMT1: `Tomorrow your store turns read-only

The free period for {{.store_name}} ends tomorrow. With no payment method on file your admin becomes read-only and customers can browse and fill their carts but cannot check out.

Nothing is deleted. Add a payment method and everything resumes straight away.
{{if .billing_url}}
Set up payment: {{.billing_url}}
{{end}}
Need help or a little more time? Contact Mark8ly support and we will sort it out.

Mark8ly`,

	TemplateTrialHasPMT1: `Your {{.plan}} plan starts tomorrow

The free trial for {{.store_name}} ends tomorrow, and your {{.plan}} plan begins. We will charge the card on file — nothing for you to do.

If you would rather change plan, you can do that before the charge.

Mark8ly`,

	TemplateTrialStartedBilled: `Welcome to the Mark8ly family

Thank you — payment for {{.store_name}} went through and your {{.plan}} plan is active, billed {{.period}}. Everything is switched back on and your store is open for business.
{{if .invoice_url}}
View your invoice: {{.invoice_url}}
{{else if .billing_url}}
Your receipt is in your billing settings: {{.billing_url}}
{{end}}
We are glad to have you with us.

Mark8ly`,

	TemplateTrialExpired: `Your store is now read-only

The free period for {{.store_name}} has ended and no payment method was added. You can still sign in and view your orders, products and customers, but changes are paused and customers cannot place orders.

Nothing has been deleted. Set up payment and the store resumes immediately — no further steps.
{{if .billing_url}}
Set up payment: {{.billing_url}}
{{end}}
Need help or a little more time? Contact Mark8ly support and we will sort it out.

Mark8ly`,

	TemplateWinBack: `Your store is still here

{{.store_name}} has been closed for a month. Everything — products, orders, settings — is exactly as you left it.

If you want to pick it back up, use the code {{.promo_code}} when you reopen your store and we will take {{.percent_off}}% off your first {{.duration_months}} months.

Enter it under Promo code in your Mark8ly billing settings.

Mark8ly`,

	TemplateWinBackNoOffer: `Your store is still here

{{.store_name}} has been closed for a month. Everything — products, orders, settings — is exactly as you left it.

Nothing has been deleted. Whenever you want to reopen it, add a payment method and choose a plan in your Mark8ly billing settings — the storefront comes back straight away.

Mark8ly`,

	TemplateMigrationFastPathApproved: `Your migration request is approved

We reviewed the evidence you sent for {{.store_name}} and approved your migration request. Nothing further is needed from you.

You can see the current state of your plan any time in your Mark8ly billing settings.

Mark8ly`,

	TemplateMigrationFastPathRejected: `We could not approve your migration request

We reviewed the evidence you sent for {{.store_name}} and were not able to approve the migration request this time.

Your store is unaffected — this changes nothing about your current plan, and you can submit a new request with different evidence.

If you would like to know more about this decision, reply to this email and our team will go through it with you.

Mark8ly`,

	TemplateSubscriptionCancelled: `Your plan is cancelled

We have cancelled the plan for {{.store_name}}, as you asked.{{if .ends_on}} Your store stays open until {{.ends_on}}, and you will not be charged again.{{else}} You will not be charged again.{{end}}

Changed your mind? Undo the cancellation in your Mark8ly billing settings before then and nothing changes.

Mark8ly`,

	TemplateNewOrder: `You have a new order

{{.store_name}} received order {{.order_number}}{{if .order_total}} for {{.order_total}}{{end}}.

Open it to pack and ship it.{{if .order_url}}

View the order: {{.order_url}}{{end}}

Mark8ly`,

	TemplatePaymentSettingsChanged: `Your payment settings changed

{{.change}} on {{.store_name}}{{if .changed_by}} by {{.changed_by}}{{end}}.

This decides where your customers' payments go. If you did not expect it, check Settings → Payments and your team list now.{{if .settings_url}}

Review payment settings: {{.settings_url}}{{end}}

Mark8ly`,

	TemplateAssistedSetupReviewReady: `Your store is ready for review

We have finished setting up {{.store_name}}. Approve it, or tell us what to change. If we do not hear from you by {{.auto_approve_on}}, we approve it for you.

{{if .review_url}}Review your store: {{.review_url}}{{end}}

Mark8ly`,
	TemplateAISetupReadyToCheck: `Your products are ready to check

We have read your files for {{.store_name}}. Check the products, fix anything we flagged, then create your store. Nothing is added to your store until you do.

{{if .review_url}}Check your products: {{.review_url}}{{end}}

Mark8ly`,
	TemplateAISetupDone: `Your store is set up

We have added your products, categories and stock to {{.store_name}}. Products keep the status they had in your file, so check them before you open for orders.

{{if .review_url}}See what we added: {{.review_url}}{{end}}

Mark8ly`,

	TemplateAISetupLink: `Set up your store from your files

Open this link on a computer to bring your products and photos into {{.store_name}} from a spreadsheet or another shop's export. Nothing is added until you check it and press Create.

{{if .review_url}}Set up from my files: {{.review_url}}{{end}}

Mark8ly`,

	TemplateAssistedSetupAutoApproved: `We approved your setup automatically

The setup of {{.store_name}} waited 7 days for your review, so we approved it. Our team no longer has access to your files, and support can help with any change.

{{if .review_url}}View assisted setup: {{.review_url}}{{end}}

Mark8ly`,
}
