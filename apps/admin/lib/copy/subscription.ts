/**
 * Subscription billing copy — single source of truth for all billing
 * panel strings in the admin app.
 *
 * Voice: calm, editorial, confident. Never urgency language.
 * All strings centralised here so a reviewer can catch voice drift in one file.
 *
 * See plan §B (Editorial copy voice) for correct vs wrong examples.
 */

export const subscriptionCopy = {
  /**
   * Admin shell banners — top-of-page notifications for billing states.
   *
   * Voice: calm, editorial, factual. Never urgency language, no exclamation
   * marks, no emoji.
   *
   * See plan §B (Editorial copy voice) for correct vs wrong examples.
   */
  banners: {
    failedPayment: {
      heading: "Payment didn't go through",
      bodyTemplate: (retryDate: string) =>
        `Your most recent payment did not go through. We'll retry on ${retryDate}.`,
      cta: 'Add a new card',
    },
    // Shown when the billing portal cannot be opened. The detail line
    // carries the underlying error, because "something went wrong" on a
    // billing control is indistinguishable from the button being broken.
    portalError: "Couldn't open billing",

    /**
     * Read-only terminal states: expired, store_closed, pending_hard_delete.
     *
     * These were the only billing states with NO banner, which is the
     * reason an expired merchant saw a generic "Something went wrong"
     * instead of being told what had happened. Highest priority in
     * BannerStack: every other banner describes a state you can trade in,
     * and these describe one you cannot.
     *
     * Voice unchanged -- calm and factual. The merchant has lost access to
     * their own shop; urgency language on top of that reads as gloating.
     */
    readOnly: {
      expired: {
        heading: 'Your trial has ended',
        body:
          'Your store is read-only and customers cannot place orders. You can still view ' +
          'your orders, products and customers, and export your data. Set up payment to resume.',
      },
      storeClosed: {
        heading: 'Your store is closed',
        body:
          'Your storefront is no longer serving customers and your admin is ' +
          'read-only. Your data is intact — add a card to reopen the store.',
      },
      pendingHardDelete: {
        heading: 'Your store is scheduled for deletion',
        body:
          'Your admin is read-only and this store is queued for permanent ' +
          'deletion. Add a card to restore it, or export your data while it ' +
          'is still available.',
      },
      cta: 'Add a card',
    },
    paymentActionRequired: {
      heading: 'Your bank needs to confirm this payment',
      bodyTemplate: (daysLeft: number) =>
        `Review the invoice to complete authentication. You have ${daysLeft} days before this affects your subscription.`,
      // T-14 / T-7 / T-1 tone escalation — still calm, just more specific.
      t14Body:
        'Your bank needs to confirm this payment. You have 14 days to complete authentication.',
      t7Body:
        'Your bank needs to confirm this payment. You have 7 days to complete authentication.',
      t1Body:
        'Your bank needs to confirm this payment. You have 1 day to complete authentication.',
      cta: 'Review the invoice',
    },
  },

  /**
   * Plan-change page — /settings/billing/plan-change
   *
   * Voice: calm, editorial, confident. Never urgency language.
   * Note: upgrade copy describes an immediate charge (factual);
   * downgrade copy describes a deferred switch (also factual).
   */
  planChange: {
    heading: 'Change plan',
    intro:
      'Upgrades take effect immediately and charge a prorated amount. Downgrades wait until your current period ends.',

    // Shown below the picker when an upgrade is selected.
    // `amount` is a pre-formatted currency string, e.g. "$12.00".
    upgradeProrationNote: (amount: string) =>
      `You'll be charged ${amount} now for the remainder of this period.`,

    // Shown below the picker when a downgrade is selected.
    // `effectiveAt` is a pre-formatted date string, e.g. "1 May 2026".
    downgradeScheduledNote: (effectiveAt: string) =>
      `You'll move to the new plan on ${effectiveAt}.`,

    // Starter is the only self-serve plan; anything bigger is by hand.
    talkToUs:
      'Need more storefronts, more campaign emails or your own branded app? Contact us at',

    applyCta: 'Apply change',
    cancelCta: 'Cancel',

    toastSuccess: 'Plan changed.',
    toastScheduled: 'Plan change scheduled.',
    toastError: "Couldn't change plan. Please try again.",
    toastAddCardFirst: 'Add a card first \u2014 use Keep your store on the Billing page.',

    // Blocking decision messages
    blockReadOnly:
      'Your subscription is not currently eligible for a plan change.',
    blockCurrency:
      'The selected currency does not match your billing currency.',
    blockStoreCount: (count: number, limit: number) =>
      `You have ${count} active stores but the target plan allows ${limit}. Archive stores to proceed.`,

    // Period toggle labels
    periodMonthly: 'Monthly',
    periodAnnual: 'Annual',

    // Plan option labels
    currentPlanLabel: 'Current plan',

    // Period switch copy
    periodSwitchNote:
      'Switching to annual takes effect immediately and adjusts your next invoice.',

    // Loading state
    loadingPreflight: 'Calculating\u2026',
  },

  billing: {
    heading: 'Billing',
    description: 'Your plan, payment method, and invoices.',

    // ─── Plan card ──────────────────────────────────────────────────────
    planCardHeading: 'Current plan',
    planCardDescription: 'Your active subscription and billing period.',
    renewsOn: (date: string) => `Renews on ${date}`,
    trialEnds: (date: string) => `Trial ends ${date}`,
    cancelScheduled: 'Your subscription will end at the close of the current period.',
    cancelScheduledNote: (periodEnd: string) =>
      `Cancellation scheduled \u2014 full access continues until ${periodEnd}.`,
    restoreCta: 'Restore subscription',
    toastRestored: 'Subscription restored.',
    toastRestoreError: "Couldn't restore. Please try again.",
    changePlan: 'Change plan',
    cancelSubscription: 'Cancel subscription',
    contactSales: 'Contact sales',

    // ─── Invoices panel ─────────────────────────────────────────────────
    invoicesHeading: 'Invoices and receipts',
    invoicesDescription:
      'Your billing history, with downloadable PDFs for each charge.',
    invoicesEmpty:
      'No invoices yet. We\u2019ll list them here once your first charge lands.',
    invoicesError: 'Couldn\u2019t load invoices. Try again in a moment.',
    invoiceColDate: 'Date',
    invoiceColNumber: 'Invoice',
    invoiceColAmount: 'Amount',
    invoiceColStatus: 'Status',
    invoiceColActions: '',
    invoiceDownloadPdf: 'Download PDF',
    invoiceView: 'View',
    manageInPortal: 'Manage in portal',
    openPortalCta: 'Open billing portal',
    openingPortal: 'Opening portal\u2026',

    // ─── Payment method panel ────────────────────────────────────────────
    paymentMethodHeading: 'Payment method',
    paymentMethodDescription: 'The card charged at each renewal.',
    cardEnding: (brand: string, last4: string) =>
      `${brand.charAt(0).toUpperCase()}${brand.slice(1)} ending in \u2022\u2022\u2022\u2022 ${last4}`,
    linkPaymentMethod: (email: string) =>
      email ? `Link \u2022 ${email}` : 'Link payments',
    renewsAutomatically: (date: string) =>
      `Renewed automatically on ${date}`,
    updateCard: 'Update card',
    noPaymentMethod: 'No payment method on file.',
    addPaymentMethod: 'Add payment method',

    // ─── White-label app panel ────────────────────────────────────────────
    whiteLabelAppHeading: 'White-label app',
    whiteLabelAppActive:
      'Your branded iOS and Android app is active.',
    whiteLabelAppCta: 'Manage app credentials',
    whiteLabelAppUpsell:
      'Add the white-label app to publish iOS and Android builds of your storefront.',
    whiteLabelAppAddCta: 'Add white-label app',

    // ─── Missing subscription row ───────────────────────────────────────
    //
    // Replaced the old "Set up billing" CTA (#827). That button existed
    // because nothing created a subscription row at signup, so every store
    // arrived here needing one — and pressing it was what started the 90-day
    // trial. Onboarding creates the row now, so a store without one is our
    // data problem, and the copy says so rather than handing the merchant a
    // button to run our migration.
    missingSubscription:
      'We can\u2019t find your billing details. This is on our side \u2014 contact us and we\u2019ll put it right.',

    // ─── Error / loading states ─────────────────────────────────────────
    loadingError: 'Something went wrong loading your plan.',
    retryLabel: 'Retry',
    inactiveRedirect:
      'Your subscription needs attention. Opening billing\u2026',
    inactiveBanner: (status: string) =>
      `This workspace is ${status}. Resolve billing to continue.`,

    // ─── Skeleton aria ───────────────────────────────────────────────────
    loadingAriaLabel: 'Loading billing information',
  },

  /**
   * "Keep your store" card — top of /settings/billing. One public plan
   * (Studio), so this is a keep-paying decision, not a plan picker. Never
   * name a second plan here.
   */
  keepStore: {
    heading: 'Keep your store after your trial',
    trialLine: (date: string, storeName: string) =>
      `Your trial ends on ${date}. Add a card to keep ${storeName} running.`,
    expiredLine: (storeName: string) =>
      `Your trial has ended. Add a card to reopen ${storeName}.`,
    noChargeUntil: (date: string) => `You won't be charged until ${date}.`,
    addCard: 'Add card',
    periodMonthly: 'Monthly',
    periodAnnual: 'Annual',
    annualSaving: (amount: string) => `Save ${amount}`,
    pricePerMonth: (amount: string) => `${amount} a month`,
    pricePerYear: (amount: string) => `${amount} a year`,
    summary: (period: string | null, date: string, card: string) =>
      ['Studio', period, date && `next payment ${date}`, card].filter(Boolean).join(' · '),
    cardEnding: (brand: string, last4: string) =>
      `${brand.charAt(0).toUpperCase()}${brand.slice(1)} ending ${last4}`,
    switchToAnnual: 'Switch to annual',
    switchToMonthly: 'Switch to monthly',
    changeCard: 'Change card',
    cancel: 'Cancel',
    cancelTrial: 'Cancel trial',
    footerPrompt: 'Need more stores or a custom setup?',
    footerLink: 'Talk to us',
    cardAdded: 'Card added',
    errorCurrencyMissing:
      "We couldn't find your billing currency. Contact support and we'll set it up.",
    errorNotEligible: 'Your plan is already active.',
  },

  /**
   * Promo-code redemption panel — /settings/billing (#770).
   *
   * Voice: calm, editorial, factual. The refusal sentences carry the whole
   * feature. Five of the eight reasons mean the code is FINE — it has been
   * fully claimed, already used, or cannot combine with this plan, period or
   * price floor — and saying "invalid or expired" for those sends a merchant
   * to support holding a code that works. Two of them (wrong_plan,
   * annual_only) name the change that would make the code work; one
   * (unknown_discount_type) is our own data fault and must never read as the
   * merchant's mistake.
   *
   * `invalid_or_expired` is the only reason that covers two server-side
   * cases, and its sentence says so rather than picking one. The server
   * merges "no such code" with "past its end date" on purpose — telling them
   * apart would confirm which codes are real to anyone typing strings — so
   * the copy must not imply we know which of the two it was.
   */
  promo: {
    heading: 'Promo code',
    description:
      'If you have a code from us, redeem it here. The discount shows on your next invoice.',
    inputLabel: 'Promo code',
    inputPlaceholder: 'Enter your code',
    submitCta: 'Redeem code',
    submitInProgress: 'Checking\u2026',

    /** Shown when the field is submitted empty. Never reaches the server. */
    emptyCode: 'Enter the code from your email to redeem it.',

    /**
     * Merchant-facing sentence for each machine-readable rejection reason.
     *
     * Keyed by PromoRejectReason. Every value is a distinct sentence: two
     * reasons sharing one string would put the merchant back where this
     * issue found them, told nothing they can act on.
     */
    rejected: {
      invalidOrExpired:
        'We don\u2019t recognise that code, or it has passed its end date. Check the spelling and try again \u2014 codes are not case-sensitive.',
      maxRedemptionsReached:
        'This offer has been fully claimed. Your code was genuine \u2014 it has simply reached the number of redemptions it was issued for, so there is nothing to fix on your side.',
      maxPerEmailReached:
        'You have already redeemed this code. Each code can be used once per account, and the discount from your first redemption still stands.',
      wrongPlan: (plan: string) =>
        `This code does not apply to the ${plan} plan. It is a valid code \u2014 change plan and it will work.`,
      annualOnly:
        'This code applies to annual billing only. It is a valid code \u2014 switch to annual billing and it will work.',
      belowAbsoluteFloor: (plan: string) =>
        `This code is valid, but the discount would take your ${plan} plan below the lowest price we can bill it at in your currency. Changing plan may let you use it; otherwise contact us and we will find something that works.`,
      currencyNotCovered:
        'We cannot apply this code to a subscription billed in your currency yet. Contact us with the code and we will apply the discount by hand.',
      unknownDiscountType:
        'Something is wrong with this code on our side \u2014 it is not set up correctly. Contact us with the code and we will fix it.',
      trialNotExtendable:
        'This code adds days to a free trial, and yours has already ended or converted to a paid plan. The code itself is fine \u2014 contact us and we will see what we can do.',
      discountAlreadyActive:
        'Your subscription already has a discount, and only one can run at a time. You can use this code once the current discount has ended.',
    },

    /**
     * Confirmation sentences.
     *
     * Both state the new price and that it starts on the NEXT invoice. That
     * is what actually happens: applying a code attaches a Stripe coupon to
     * the subscription's discounts (AddSubscriptionDiscount) and nothing
     * re-bills the current period, so "applied immediately" would be untrue
     * and "you have been charged less today" doubly so.
     *
     * `appliedForMonths` is used only when the response carries BOTH a
     * whole-percentage discount and a month bound. A code with a flat amount
     * off, or no bound on how long it runs, cannot be described by that
     * sentence \u2014 so it gets `applied`, which claims only the number the
     * response actually contains. Same rule the win-back email follows
     * (#727): never invent the part of an offer the data does not state.
     */
    appliedForMonths: (percentOff: string, months: number, price: string) =>
      `Code applied. ${percentOff}% off for your next ${months === 1 ? 'month' : `${months} months`} \u2014 your plan is ${price} until then, starting with your next invoice.`,
    applied: (price: string) =>
      `Code applied. Your plan is ${price}, starting with your next invoice.`,
    /** Used when the server returned no currency, so no price can be quoted. */
    appliedNoPrice:
      'Code applied. The discount shows on your next invoice.',

    /**
     * Trial-extension confirmations (#620).
     *
     * The DATE comes from the response and is never recomputed here: the
     * extension is applied to the subscription's effective trial end, which
     * may already carry an operator's extension this client cannot see, so
     * "today + N days" would show the merchant a date we did not write.
     *
     * `appliedTrialDaysOnly` is the whole sentence for a code that grants
     * days and no discount \u2014 a shape the console mints deliberately, and
     * one that needs no Stripe coupon at all.
     */
    appliedTrialDaysOnly: (days: number, endsOn: string) =>
      `Code applied. Your trial is extended by ${days === 1 ? 'a day' : `${days} days`} and now ends on ${endsOn}.`,
    /** Appended when a code grants days AND a discount. */
    appliedTrialDaysSuffix: (days: number, endsOn: string) =>
      ` Your trial is also extended by ${days === 1 ? 'a day' : `${days} days`}, to ${endsOn}.`,

    /** Non-refusal failures \u2014 the code was never judged. */
    networkError:
      'We could not reach billing just now. Your code has not been used \u2014 try again in a moment.',
  },

  /**
   * Trial banners + email ramp visualizer (§5, §5.3).
   *
   * Voice: calm, editorial. Trials are a positive state — never urgency.
   * No "!", no "Hurry", no "Don't lose access".
   * Correct: "Your trial ends 18 April. Add a payment method to continue."
   * Wrong:   "Trial ending soon! Don't lose access!"
   */
  /** Escalating free-period notices driven by the server's billing_gate phase. */
  gate: {
    notice: {
      heading: (days: number) => `Your free period ends in ${days} ${days === 1 ? 'day' : 'days'}`,
      body: 'Set up payment to keep your store running without interruption. You can choose monthly or annual billing.',
    },
    warning: {
      heading: (days: number) => `${days} ${days === 1 ? 'day' : 'days'} left \u2014 please set up payment`,
      body: 'Add a payment method to avoid any disruption to your business.',
    },
    urgent: {
      heading: (days: number) =>
        days <= 1 ? 'Your store turns read-only tomorrow' : `Your store turns read-only in ${days} days`,
      body: (date: string | null) =>
        `${date ? `On ${date} your` : 'Your'} admin becomes read-only and customers will not be able to place orders until payment is set up.`,
    },
    cta: 'Set up payment',
    footerCta: 'Set up payment',
  },

  trial: {
    banner: {
      // Whole sentence = text + cta (the cta is the link). Never mention a plan name.
      text: (days: number) =>
        `Your trial ends in ${days === 1 ? '1 day' : `${days} days`}.`,
      cta: 'Add a card to keep your store.',
    },
    /**
     * Email ramp timeline visualizer (§5.3).
     *
     * Spec §5.3 defines the operational ramp (Days 1–3: 500/day, Days 4–7:
     * 2,000/day, Days 8+: full allowance). The visualizer surfaces this as
     * four UI milestones grouped by meaningful trial phases, using broader
     * daysFromSignup thresholds (0, 14, 30, 60) for clear visual progression.
     * The limit text references the spec-defined caps.
     *
     * daysFromSignup marks the inclusive start of each window and is used by
     * EmailRampVisualizer to determine which milestone is current.
     */
    emailRamp: {
      heading: 'Email sending limits during your trial',
      intro:
        'We raise your sending limit as you progress through the trial. This protects your domain reputation and our deliverability.',
      milestones: [
        { daysFromSignup: 0, label: 'Days 1\u201314', limit: '100 outbound/day' },
        { daysFromSignup: 14, label: 'Days 15\u201330', limit: '500 outbound/day' },
        { daysFromSignup: 30, label: 'Days 31\u201360', limit: '2,000 outbound/day' },
        {
          daysFromSignup: 60,
          label: 'Days 61\u201390',
          limit: 'Unlimited (subject to abuse review)',
        },
      ] as const,
      currentBadge: 'Currently',
      footnote:
        'After signup, sending limits take effect within 24 hours of each milestone. Upgraded plans lift limits immediately.',
    },
  },

  /**
   * Store-close-before-downgrade flow — /admin/stores/close-before-downgrade
   *
   * Voice: editorial, calm, matter-of-fact. Frame as a choice, not an alarm.
   * Never: "URGENT", "WARNING", exclamation marks, or urgency language.
   */
  storeDowngrade: {
    heading: 'Choose what happens to your over-cap stores',
    introTemplate: (target: string, limit: number, overBy: number) =>
      `The ${target} plan includes ${limit} stores — you have ${overBy} over your cap. Choose what happens to each. Your plan won't change until you resolve every over-cap store.`,
    closeLabel: 'Close',
    closeHelp:
      'Freezes the storefront and shows a closed page to visitors. Your store slot is preserved — reopen it at any time by upgrading your plan.',
    deleteLabel: 'Delete',
    deleteHelp:
      'Permanently removes the store and frees the slot on your plan. Your data is kept for 60 days — contact support to restore within that window.',
    inFlightOrdersTemplate: (n: number) =>
      n === 0
        ? 'No in-flight orders.'
        : `${n} order${n === 1 ? '' : 's'} in flight — export before closing or deleting.`,
    exportCsvCta: 'Export orders CSV',
    confirmHeading: 'Confirm your choices',
    confirmCta: 'Apply changes and downgrade',
    toastSuccess: 'Stores updated. Downgrade scheduled.',
    toastError: "Couldn't apply your choices. Try each store individually.",
  },

  taxId: {
    heading: 'Tax registration',
    intro:
      'We verify your tax ID with the registry of your business country. Verified stores get proper tax treatment on invoices.',
    businessNameLabel: 'Legal business name',
    countryLabel: 'Country of registration',
    taxIdLabel: 'Tax ID',
    taxIdHelp:
      'Format depends on your country \u2014 for the UK this is your VRN; for India it\u2019s your GSTIN.',
    billingAddressLabel: 'Billing address (optional)',
    billingAddressHelp:
      'Some registries require an address match. Leave blank if unsure.',
    submitCta: 'Submit for verification',
    updateCta: 'Update tax ID',
    toastSubmitted: 'Tax ID submitted for verification.',
    toastError: "Couldn\u2019t submit. Check the format and try again.",
    status: {
      validatedHeading: 'Tax ID verified',
      validatedBody:
        'Your tax ID is verified and will appear on customer invoices.',
      pausedRegistryHeading: 'Verification paused \u2014 registry unavailable',
      pausedRegistryBody:
        "The registry for your country isn\u2019t responding right now. We\u2019ll retry automatically; your 90-day clock is paused during this time.",
      pausedSeaHeading: 'Under manual review',
      pausedSeaBody:
        'Your submission is in our manual review queue. Most cases clear within 2 business days. Your clock is paused during review.',
      rejectedHeading: 'Verification failed',
      rejectedBodyTemplate: (code: string) =>
        `We couldn\u2019t verify your tax ID (${code}). Check the format and resubmit.`,
    },
  },

  attestation: {
    heading: 'Business entity attestation',
    intro:
      'Sole proprietors and individuals selling in the US or Canada must attest that their store is operated by a registered business entity before we can process customer payments for tangible goods over certain thresholds.',
    countryLabel: 'Jurisdiction',
    checkboxLabel:
      'I attest that this store is operated by a registered business entity in my selected jurisdiction.',
    /**
     * checkbox_version token sent to the backend. Increment when the
     * checkboxLabel copy changes so audit rows can be traced to the exact
     * wording the merchant acknowledged.
     */
    checkboxVersion: 'v1' as const,
    submitCta: 'Sign attestation',
    toastSigned: 'Attestation signed.',
    toastError: "Couldn\u2019t save your attestation. Try again.",
    signedHeading: 'Attestation on file',
    signedBodyTemplate: (acceptedAt: string) =>
      `You signed this attestation on ${acceptedAt}. Contact support to update or revoke.`,
    supportHint:
      'To update or revoke this attestation, contact our support team.',
  },

  /**
   * Dunning email preview — CSM-only internal tool.
   *
   * T+1 / T+3 / T+7 / T+14 templates. Voice: editorial, calm, factual.
   * Never urgency language, no exclamation marks, no emoji.
   */
  dunningPreview: {
    subjectLabel: 'Subject',
    t1: {
      subject: 'A note about your payment',
      body: (retryDate: string) =>
        `Your most recent payment did not go through. We will retry your card on ${retryDate}.\n\nIf you would prefer to use a different card, you can add a new one from your billing settings. No action is needed if you would like to wait for the retry.\n\nThank you for being a Mark8ly merchant.`,
    },
    t3: {
      subject: 'Your most recent payment',
      body: (retryDate: string) =>
        `We have been unable to collect payment for your subscription. Our next retry is scheduled for ${retryDate}.\n\nTo avoid any interruption to your store, we recommend adding a new card from your billing settings before that date.\n\nIf you have already updated your payment method, no further action is needed.`,
    },
    t7: {
      subject: 'Your account is on pause',
      body: (retryDate: string) =>
        `Your subscription is currently on hold following several unsuccessful payment attempts. Your store is not visible to customers at this time.\n\nWe will retry your card on ${retryDate}. Adding a new payment method before that date will restore access promptly.\n\nIf you believe this is an error, please contact our support team.`,
    },
    t14: {
      subject: 'Final notice before your account moves to read-only',
      body: (retryDate: string) =>
        `This is a final notice regarding your unpaid subscription balance.\n\nIf we are unable to collect payment on or before ${retryDate}, your account will move to read-only status. You will retain access to your data, but your storefront will remain closed to customers until the balance is settled.\n\nTo restore full access, please add a new payment method from your billing settings or contact us directly.`,
    },
  },

  /**
   * White-label app lifecycle widget copy.
   *
   * Voice: calm, editorial, factual. State labels and CTAs only.
   */
  appLifecycle: {
    heading: 'App build status',
    platformApple: 'App Store (iOS)',
    platformGoogle: 'Google Play (Android)',
    states: {
      pending_credentials: 'Awaiting credentials',
      building: 'Building',
      submitted_apple: 'Submitted for review',
      submitted_google: 'Submitted for review',
      live_apple: 'Live',
      live_google: 'Live',
      live_both: 'Live',
      update_needed: 'Update needed',
      paused: 'Paused',
    } as Record<string, string>,
    ctaUploadCredentials: 'Upload credentials',
    ctaBuildNewVersion: 'Build new version',
    lastUpdatedLabel: 'Last updated',
    noAddon: null,
    updateNeededNote:
      'A new build is required. Submit updated credentials to continue.',
  },

  /**
   * Pro contact-sales form — /admin/settings/billing/pro-contact
   *
   * Voice: calm, editorial, confident. Never urgency language.
   * Correct: "Built for teams scaling past $10k orders a month. Start a conversation."
   * Wrong:   "Unlock unlimited power! Book a demo!"
   *
   * See plan §B (Editorial copy voice) for the full correct/wrong examples table.
   */
  proContact: {
    heading: 'Start a Pro conversation',
    intro:
      'Pro is built for teams scaling past $10k orders a month. Tell us a bit about your store and we\'ll get back to you within 1 business day.',
    labels: {
      companyName: 'Company name',
      contactName: 'Your name',
      contactEmail: 'Work email',
      phone: 'Phone (optional)',
      monthlyOrders: 'Monthly orders',
      currentPlatform: 'Current platform (optional)',
      migrationTimeline: 'When are you looking to move?',
      notes: 'Anything else we should know? (optional)',
    },
    monthlyOrdersHelp:
      'Approximate orders across all stores in a typical month.',
    timelineOptions: [
      { value: 'this_quarter' as const, label: 'This quarter' },
      { value: 'next_quarter' as const, label: 'Next quarter' },
      { value: 'h2' as const, label: 'Second half of the year' },
      { value: 'exploring' as const, label: 'Still exploring' },
    ],
    submitCta: 'Start a conversation',
    submittingCta: 'Sending\u2026',
    toastSuccess:
      "Thanks \u2014 we'll get back to you within 1 business day.",
    toastMailtoFallback:
      "We'll open your email client so you can send us a message directly.",
    toastError:
      "Couldn't send right now. Please email pro-sales@mark8ly.com.",
    salesEmail: 'pro-sales@mark8ly.com',
  },

  /**
   * Pro+App purchase flow — /settings/billing/pro-app-purchase
   *
   * Voice: confident, editorial. The add-on is a positive step.
   * Explain the Apple 4.2.6 attestation factually — not alarmingly.
   */
  proApp: {
    purchase: {
      heading: 'Add the White-label App',
      intro:
        'Publish a branded iOS and Android app for your storefront. You\u2019ll provide Apple and Google credentials in the next step.',
      /**
       * Apple App Store guideline 4.2.6 acknowledgement label.
       * Shown as a checkbox the merchant must tick before submitting.
       */
      apple426Label:
        'I acknowledge that my app will be built on Mark8ly\u2019s native technology and listed under my own App Store Connect account, in accordance with Apple App Store guideline 4.2.6.',
      /** Attestation text sent verbatim to the backend `attestation_text` field. */
      apple426AttestationText:
        'Merchant acknowledged Apple App Store guideline 4.2.6 at purchase time.',
      prorationNote: (today: string, renewal: string) =>
        `${today} today, pro-rated to co-terminate with your annual Pro renewal on ${renewal}.`,
      nextRenewalNote: (amount: string, date: string) =>
        `Next full-year charge: ${amount} on ${date}.`,
      submitCta: 'Add to plan',
      toastPurchased: 'Welcome to Mark8ly White-label App.',
      /**
       * Shown when Stripe returns a hosted invoice URL for SCA/3DS.
       * The URL is opened in a new tab.
       */
      toastPaymentAction:
        'Complete payment authentication in your bank, then upload credentials.',
      toastError: "Couldn\u2019t complete the purchase. Please try again.",
      alreadyActiveHeading: 'White-label App is active on your plan',
      alreadyActiveBody:
        'Your add-on is live \u2014 upload or update your Apple and Google credentials to publish updates.',
      alreadyActiveCta: 'Manage credentials',
      needsProHeading: 'Upgrade to Pro to add the White-label App',
      needsProBody:
        'The White-label App is a Pro-plan add-on. Upgrade to Pro to continue.',
      needsProCta: 'View plans',
    },
  },

  /**
   * App credential upload — /settings/billing/pro-app-purchase/credentials
   *
   * Voice: editorial, calm, factual. Security information is stated
   * matter-of-factly — never alarming or defensive.
   */
  appCredentials: {
    heading: 'App Store credentials',
    intro:
      'Both sets of credentials are required before your app can be published. They\u2019re stored encrypted in Google Secret Manager and never leave your browser as plaintext after upload.',
    apple: {
      heading: 'Apple App Store Connect',
      help: "You\u2019ll need an App Store Connect API key. See the setup guide for step-by-step instructions.",
      keyIdLabel: 'Key ID',
      issuerIdLabel: 'Issuer ID',
      p8FileLabel: 'Private key (.p8 file)',
      submitCta: 'Save Apple credentials',
      uploadedTemplate: (at: string) => `Uploaded ${at}`,
      replaceCta: 'Replace',
    },
    google: {
      heading: 'Google Play Console',
      help: 'Upload your Google Cloud service account JSON with Play Console access.',
      serviceAccountLabel: 'Service account JSON file',
      submitCta: 'Save Google credentials',
      invalidJsonError: "That doesn\u2019t look like a valid service account JSON.",
    },
    toastUploaded: 'Credentials saved.',
    toastError: "Couldn\u2019t save credentials. Please check the file and try again.",
    supportHint: 'Having trouble?',
    supportCta: 'Contact support',
  },
} as const

export type SubscriptionCopy = typeof subscriptionCopy
