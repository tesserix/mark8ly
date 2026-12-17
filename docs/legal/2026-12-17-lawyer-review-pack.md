# Mark8ly legal documents: review pack for counsel

**Prepared for review by qualified counsel; not legal advice.**

- Prepared: 2026-12-17, by the Mark8ly product team from the source code and live configuration.
- Entity: Tesserix Pty Ltd (ACN 694 070 865), New South Wales, Australia. Product: Mark8ly, an
  ecommerce platform for small sellers (online store, admin dashboard, iOS/Android admin app).
- Tracking: GitHub issues #1321 (lawyer review), #1320 (EU/UK representatives, NZ GST), #900
  (go-live blockers).

This pack does three things: lists the documents, records the factual corrections made on
2026-12-17 so you review the current text, and sets out the questions that need a legal decision.
Where this pack describes options, it describes them; choosing between them is for you and the
owner.

---

## 1. Document inventory

All documents are published on `https://mark8ly.com`. "Last updated" is the date shown on the page.

| Document | URL | Purpose | Last updated |
|---|---|---|---|
| Privacy policy | `/privacy` (also `/app-legal/privacy` in the mobile app, no site header) | Tesserix as controller for seller accounts and the website. Rights under APPs, GDPR, UK GDPR, CCPA/CPRA, DPDP | 17 December 2026 |
| Privacy for shoppers | `/shopper-privacy` (linked from every store footer) | Notice to shoppers on seller stores: seller is controller, Mark8ly processes for the seller | 17 December 2026 |
| Terms of service | `/terms` (also `/app-legal/terms`) | Contract with sellers: pricing, licence, liability cap, indemnity, NSW law | December 2026 |
| Acceptable use policy | `/acceptable-use` | Prohibited goods and conduct, enforcement, appeals | April 2026 |
| Cookie policy | `/cookies` | Cookies and similar storage, categories, consent posture | 17 December 2026 |
| Refunds policy | `/refunds` | 90-day trial, 14-day refund window, White-label App add-on, ACL statement | April 2026 |
| Security | `/security` | Technical and organisational measures (incorporated into the DPA as Annex II) | 17 December 2026 |
| Sub-processors | `/sub-processors` | Article 28 sub-processor register, 14-day change notice | 17 December 2026 |
| Data Processing Addendum | `/dpa` (noindex) | Controller (seller) to processor (Tesserix) terms, auto-accepted at sign-up, SCC Module 2 by reference | December 2026 |
| Delete your account | `/delete-account` | How deletion works; what is retained (required by Apple and Google) | No date shown |
| Legal hub | `/legal` | Index of the above | No date shown |
| Agency partner terms | `/partners` (noindex, not in footer) | Partner programme terms: trial extension codes, free studio store | December 2026 |

Source files: `apps/onboarding/app/<path>/page.tsx`; privacy and terms text is in
`apps/onboarding/components/legal/privacy-content.tsx` and `terms-content.tsx`.

---

## 2. What changed on 2026-12-17 (Part A)

The documents were already updated for the move from Google Cloud to AWS (Mumbai) in an earlier
pass. This pass compared every factual statement about our own systems with the code and the
live site, and corrected the ones that were wrong. **No legal term was changed**: no fee, refund
rule, liability cap, indemnity, governing law, DPA mechanism or notice period.

| Document | Was | Now | Evidence |
|---|---|---|---|
| Sub-processors | Cloudflare: "DNS, CDN, DDoS protection, Cloudflare Tunnel"; request metadata and IP addresses | Cloudflare: DNS only for mark8ly.com; DNS lookups only | Since the 2026-12-10 cutover all records are DNS-only CNAMEs to Amazon CloudFront; responses carry CloudFront headers and no Cloudflare headers |
| Sub-processors | Push only via Firebase Cloud Messaging, "admin, storefront" apps | Added Expo (push relay, US) and Apple (APNs, Sign in with Apple); FCM limited to Android admin app | The API sends every push to Expo's service; there is no released shopper app |
| Sub-processors | Sentry not listed | Added Sentry (crash reporting, EU/Germany) | Crash reporting ships in production builds of the admin app |
| Sub-processors | PostHog: websites only, "nothing stored" | PostHog also in the admin mobile app, with an on-device ID; captures page speed and uncaught errors | Mobile analytics module; web analytics settings |
| Cookie policy | Listed a "CSRF token" and a "Tenant context" cookie | Removed both (neither exists); added the sign-in check (about 5 min), cart identifier (up to 72 h) and referral (30 days) cookies that do exist | Cookie names and lifetimes in code |
| Cookie policy | Cloudflare Web Analytics and a Cloudflare anti-bot cookie | Removed; Cloudflare no longer sits in the traffic path | As above |
| Shopper privacy | "One [cookie] to remember your cart" | Cart contents are in browser local storage; lists the cookies a store actually sets | Storefront cart and cookie code |
| Security | "Cloudflare in front of the stack for DDoS protection, bot management" | AWS WAF on CloudFront and Cognito sign-in, AWS Shield Standard; Cloudflare is DNS only | Infrastructure config |
| Security | "Mandatory code review on every change" | "Every change lands through a pull request that must pass the required CI checks" | Repository rules require a PR and checks but zero approving reviews |
| Security | Sign-in: Cognito and Google | Adds Sign in with Apple (iOS admin app) and passkeys (public keys only stored) | Auth code and database schema |
| Security, Privacy | Non-Mumbai sub-processors: payments, email, source control, push | Adds analytics and crash reporting | As above |

Already correct before this pass (verified, not changed): hosting on AWS ap-south-1 (Mumbai);
passwords held by Amazon Cognito; Google Identity Platform no longer named anywhere; the cookie
policy no longer says analytics are "rolling out"; PostHog is in the sub-processor list; OpenPanel
has been removed from the code; the sign-up country list is AU, CA, DE, ES, FR, GB, IE, IT, NL, NZ,
US, IN (Ireland now has its country data, migration 000205).

Not verifiable from the code, left as written, and the owner should confirm before you rely on
them: MFA on every staff account with production access; AWS CloudTrail logging; backup rotation
within 90 days (the code checks only a minimum of 14 days' database backup retention in
production); "working toward SOC 2 Type I"; a signed or accepted DPA with every listed vendor
(Expo, Apple, Sentry, PostHog, Resend, Cloudflare, GitHub, Google, Stripe, Razorpay, AWS).

---

## 3. Open legal questions, in priority order

Priority reflects launch risk as we understand it. You may weigh it differently.

### Q1. EU and UK representatives (GDPR Art 27, UK GDPR Art 27), #1320

- **Where:** Privacy policy §1 and §14 name no representative. Sign-up accepts DE, ES, FR, IE, IT,
  NL and GB sellers.
- **Facts:** Tesserix has no establishment in the EU or UK. It offers the service to sellers in
  those countries (prices in EUR and GBP). It also processes their shoppers' data as a processor,
  and runs analytics on every store (see Q3).
- **Options:** (a) appoint EU and UK representatives and name them in the privacy policy and DPA;
  (b) rely on the Art 27(2) exemption (occasional, low-risk processing), if it applies; (c) remove
  EU and UK countries from sign-up until (a) is done.
- **Decision needed:** whether Art 27 applies, and if so which option. Option (c) is a one-line
  product change.

### Q2. Analytics: lawful basis, consent and the controller/processor split (shopper privacy)

- **Where:** Privacy policy §3 says consent is relied on "e.g., optional analytics". Cookie policy
  §1 and §4 say no analytics cookies are used, so nothing needs consent. Shopper privacy §4.
  DPA §2.2 ("generate analytics for the Controller").
- **Facts:** PostHog (EU) runs on mark8ly.com, the seller dashboard, every seller store and the
  admin mobile app. On the websites it is cookieless: no cookie or browser storage; visitors are
  counted by a daily-salted hash computed by PostHog from the IP address, which is not stored. Events carry page path, referrer,
  device type, campaign tags, store ID; seller events carry the seller's account ID. Page speed and
  uncaught errors are also captured. All stores report into **one** PostHog project owned by
  Tesserix, so Tesserix can see shopper behaviour across all sellers' stores. There is no consent
  banner or consent UI anywhere. The mobile app keeps an analytics ID on the device.
- **Questions:** (a) For shopper analytics, is Tesserix a processor for each seller, a controller
  for its own platform analytics, or both (joint controller)? The DPA covers only the processor
  role. (b) Is "cookieless" analytics outside ePrivacy Art 5(3) / PECR reg 6, given that the
  script runs on the device and reads device properties? (c) What lawful basis applies (legitimate
  interests vs consent), and does the privacy policy's mention of consent need to change? (d) Does
  the on-device ID in the mobile app need consent?
- **Decision needed:** the role, the basis, whether a consent mechanism is required (Q4), and the
  wording in the privacy policy, shopper notice and DPA.

### Q3. Shopper privacy notice and seller obligations

- **Where:** `/shopper-privacy`, store footers, DPA §11 (seller warrants its notices cover the
  processing).
- **Facts:** Sellers are presented as controllers. Many sellers are individuals or micro-businesses
  with no privacy policy of their own. The store does not create a default privacy policy for the
  seller. The platform notice tells shoppers to contact the seller first.
- **Questions:** Is the platform notice plus the seller's warranty enough, or should Mark8ly supply
  a default seller privacy policy, or require sellers to publish one before taking orders? Is the
  shopper notice adequate under GDPR Art 13/14 for the processor-side processing and for the
  controller-side analytics in Q2?

### Q4. Cookie and tracking consent requirements per market

- **Where:** Cookie policy §4 ("Functional cookies ride on your continued use of the service").
- **Facts:** Cookies in use: seller session, shopper session, Google sign-in (about 10 min),
  sign-in check (about 5 min), cart identifier (up to 72 h), referral code (30 days, stores),
  currency preference (seller dashboard), Stripe's own cookies on Stripe checkout. Local storage:
  shopper cart contents, a campaign-attribution record on mark8ly.com (used for 90 days). No
  consent UI exists.
- **Questions:** For EU (ePrivacy as implemented in each member state), UK (PECR), Australia, India,
  New Zealand, Canada, US (incl. California): which of these are strictly necessary, and which need
  consent? In particular: the 30-day referral cookie, the currency cookie, and the campaign
  attribution record in local storage. Is "continued use" acceptable for functional cookies in any
  of these markets?

### Q5. Data residency: Mumbai hosting and transfers out of the EU, UK and Australia

- **Where:** Privacy §6, DPA §8 and Annex III, sub-processors §2–3, security §8.
- **Facts:** Primary storage is AWS ap-south-1 (Mumbai, India). India has no EU or UK adequacy
  decision. The DPA incorporates SCC Module 2 (controller to processor) with Tesserix (Australia)
  as importer. Data then sits in India, with onward transfers to the US (Resend, Expo, GitHub,
  Stripe, Apple, Google) and the EU (PostHog, Sentry).
- **Questions:** (a) Is Module 2 with Tesserix as importer correct when the data is stored in
  India by an Australian processor, and is a transfer impact assessment needed for India and the
  US? (b) Are the onward transfers covered by Module 3 (processor to processor) agreements with each
  vendor, as sub-processors §3 states? (c) APP 8 (cross-border disclosure) for Australian sellers
  and shoppers: does the privacy policy give the APP 1.4(f)/(g) information about likely countries?
  (d) Do any sellers' markets require local storage?

### Q6. India DPDP Act 2023 and Rules

- **Where:** Privacy §8.1 (rights, "grievance officer" at dpo@), DPA definitions.
- **Facts:** Indian sellers sign up (prices in INR, Razorpay). Data is stored in India. The privacy
  policy names a "Data Protection Officer / grievance officer" contact address but no named person.
- **Questions:** What notice, consent and consent-manager obligations apply now that the DPDP
  Rules are being phased in? Does Tesserix act as a Data Fiduciary for seller accounts and a Data
  Processor for shopper data? Is a named grievance officer, a notice in English plus Eighth
  Schedule languages, or a specific breach timeline to the Data Protection Board required? Is the
  "DPO" title appropriate when no DPO has been formally appointed (also relevant to GDPR Art 37)?

### Q7. Australian Privacy Act and APPs

- **Where:** Privacy policy throughout, §8.1 (OAIC complaints).
- **Facts:** Tesserix is an Australian company. It may be under the A$3m small-business threshold;
  the policy commits to APP compliance regardless.
- **Questions:** Does the policy meet APP 1.4 (in particular overseas disclosure countries)? Are
  the 2024 amendments (statutory tort, automated decision notices, children's privacy) relevant?
  Is the 72-hour breach commitment consistent with the Notifiable Data Breaches scheme (30-day
  assessment)?

### Q8. NZ GST, and the GST statement in the Terms, #1320

- **Where:** Terms §3 ("not currently registered for GST, so no GST is charged on Australian
  subscriptions"). Sign-up accepts NZ sellers; NZD prices are shown.
- **Facts:** No NZ GST opinion has been obtained. Australian prices in code are documented as
  GST-exclusive with registration expected; the Terms say the price shown is the total payable.
- **Questions:** Does remote-services GST registration in NZ apply (and at what threshold)? Is the
  Terms wording right now, and what happens to the "total amount payable" statement when Tesserix
  registers for Australian GST? Owner options: obtain the opinion, or remove NZ from sign-up.

### Q9. White-label App add-on: setup fee and refund terms

- **Where:** Refunds §4; Terms §3 ("arranged with us directly rather than bought online").
- **Facts:** The add-on is priced at US$199 a month (US$2,388 a year) plus a one-time US$2,000
  setup fee. The seller dashboard contains a purchase flow that charges, in one invoice, the
  remaining part of the year plus the setup fee. That charge **does not recur**: no code bills the
  add-on again. The internal specification describes the setup fee as non-refundable. The Refunds
  policy says the add-on is "billed annually and co-terminated with your plan renewal", is
  refundable within 14 days, and the setup fee is "not refundable once we have started building
  your app". The Terms say the add-on is arranged directly, with terms agreed in writing.
- **Inconsistencies for decision:** (a) "billed annually" vs a one-off charge; (b) setup fee
  "non-refundable" (spec) vs refundable until build starts (Refunds); (c) bought online
  (dashboard flow) vs arranged directly (Terms); (d) whether a non-refundable setup fee is
  consistent with the ACL consumer guarantees for any seller who is a consumer. These are
  commercial terms; nothing was changed.

### Q10. Stripe Connect and the platform's role in sales

- **Where:** Terms §2 ("We don't act as a party to transactions between you and your customers"),
  sub-processors (Stripe row), shopper privacy §2.
- **Facts:** Sellers take payments into their own Stripe or Razorpay account. A one-click Stripe
  Connect (Standard, OAuth) option exists and is switched on in development only; production is
  still off. With Connect, charges are direct charges on the seller's account; Mark8ly adds no
  application fee. Mark8ly's own subscription billing uses Stripe under Tesserix's account.
- **Questions:** Does the Terms need Connect-specific wording (the seller's agreement with Stripe,
  Stripe's Connected Account Agreement, that Tesserix is not a party to the sale and takes no fee,
  who bears disputes and chargebacks)? For shopper data, is Stripe a sub-processor of Tesserix or
  the seller's own processor? The sub-processor list currently presents it as Tesserix's. Wording
  should be settled before Connect is turned on in production.

### Q11. Sub-processor change notice in the DPA

- **Where:** DPA §5 and Annex III (Clause 9), sub-processors §4.
- **Facts:** The DPA promises at least 14 days' notice before a new sub-processor, with a right to
  object. The register is a web page; notice is opt-in by emailing privacy@ with a subject line;
  there is no in-app or automatic email notice. This pass found four vendors already live but not
  listed (Expo, Apple, Sentry, and PostHog in the mobile app), i.e. the commitment was not met for
  them.
- **Questions:** Is opt-in email notice sufficient under Art 28(2) "general written
  authorisation"? Does the late listing of these vendors need any notice to existing sellers now?
  Should the mechanism change (for example, notice to all account owners by email)?

### Q12. Liability cap, indemnity and fairness for small sellers

- **Where:** Terms §11 (cap: fees paid in the previous 12 months), §13 (seller indemnity), DPA §12.
- **Facts:** Many sellers are on a 90-day free trial (fees paid can be zero) and are sole traders or
  small businesses. The seller indemnity is uncapped; the Tesserix cap applies to data-protection
  claims through DPA §12.
- **Questions:** Is a cap that can be zero enforceable and reasonable, including under the ACL
  unfair contract terms regime for small business contracts (penalties since November 2023)? Is a
  one-way uncapped seller indemnity likely to be unfair for a standard-form small business
  contract? Is the DPA liability approach acceptable to EU controllers?

### Q13. Other items for your review

- **Auto-acceptance of the DPA at sign-up** (Terms §5.4, DPA preamble): is this effective as a
  binding Art 28 contract?
- **Breach notice to regulators "within 72 hours"** (privacy §11, security §6): GDPR requires
  notice to the regulator within 72 hours, but the policy also promises notice to users within
  72 hours. Is that a commitment Tesserix should make?
- **Copyright takedown** (Terms §7): the notice must be made "under penalty of perjury", a US
  concept, under an Australian-law heading.
- **Children** (privacy §12 "under 16", Terms "18 or older"): consistent? Stores may sell to
  minors; does the shopper notice need to address children?
- **Acceptable use and Refunds** have not been updated since April 2026.
- **Agency partner terms** (`/partners`): free-standing, short; confirm they are enforceable as
  published.

---

## 4. Risk table

Format and scoring from the legal-risk-assessment framework: severity (1–5) × likelihood (1–5);
1–4 GREEN, 5–9 YELLOW, 10–15 ORANGE, 16–25 RED. Scores are the product team's estimate for
prioritising, for counsel to revise.

| ID | Risk | Category | Sev | Lik | Score | Level | Suggested owner action |
|---|---|---|---|---|---|---|---|
| R1 | No EU/UK Art 27 representative while EU/UK sellers can sign up (Q1) | Data privacy | 3 | 4 | 12 | ORANGE | Get counsel's view on Art 27(2); then appoint or remove EU/UK from sign-up before public launch |
| R2 | Shopper analytics across all stores in one Tesserix project, no DPA coverage for the controller role, policy says consent but there is no consent UI (Q2) | Data privacy | 4 | 3 | 12 | ORANGE | Decide role and basis with counsel; align privacy policy, shopper notice and DPA; add consent UI if advised |
| R3 | Sub-processors live before being listed, contrary to the 14-day notice promise (Q11) | Contract / data privacy | 3 | 4 | 12 | ORANGE | Register corrected 2026-12-17; ask counsel whether to notify existing sellers; add a check to the release process so new vendors are listed first |
| R4 | Liability cap of fees paid (can be zero) and uncapped seller indemnity in a standard-form small business contract (Q12) | Contract | 4 | 3 | 12 | ORANGE | Counsel to review under ACL unfair contract terms; revise if advised |
| R5 | White-label App: refunds text, spec and billing behaviour disagree (Q9) | Contract / consumer | 3 | 3 | 9 | YELLOW | Owner to decide the commercial terms; counsel to confirm ACL position; then align Refunds, Terms and the purchase flow |
| R6 | EU/UK data stored in India, onward to US; transfer mechanism and TIAs not confirmed (Q5) | Data privacy | 3 | 3 | 9 | YELLOW | Confirm SCC module structure and vendor DPAs; keep TIAs on file |
| R7 | Cookie consent: referral, currency and attribution storage set without consent in EU/UK (Q4) | Data privacy | 2 | 4 | 8 | YELLOW | Counsel to classify each item per market; add consent UI or remove non-essential items |
| R8 | NZ GST position unknown while NZ sellers can sign up (Q8) | Tax / regulatory | 3 | 3 | 9 | YELLOW | Obtain the opinion or remove NZ from sign-up |
| R9 | DPDP obligations (notice, grievance officer, Rules) not confirmed for Indian sellers (Q6) | Data privacy | 3 | 3 | 9 | YELLOW | Counsel to set the DPDP checklist; name a grievance officer |
| R10 | Sellers without their own privacy policy; reliance on seller warranty (Q3) | Data privacy | 3 | 3 | 9 | YELLOW | Decide whether to provide a default seller privacy policy |
| R11 | Stripe Connect wording absent before Connect goes live in production (Q10) | Contract / payments | 3 | 2 | 6 | YELLOW | Settle Terms wording before enabling Connect in production |
| R12 | Security page or DPA Annex II states a control that is not in place (owner to confirm MFA, CloudTrail, backups, SOC 2 plans) | Contract / regulatory | 3 | 2 | 6 | YELLOW | Owner to confirm each listed control in writing before counsel signs off |
| R13 | APP 1.4 and NDB wording gaps (Q7) | Data privacy | 2 | 2 | 4 | GREEN | Address in counsel's privacy policy edits |
| R14 | Minor drafting points (takedown wording, children, auto-accepted DPA, 72-hour user notice) (Q13) | Contract | 2 | 2 | 4 | GREEN | Address in the general review |

### Approvals needed

| Approver | Why | Status |
|---|---|---|
| Owner (Tesserix director) | Commercial terms (Q9), market scope (Q1, Q8), vendor DPAs, confirmation of security controls | Pending |
| Qualified counsel (Australian, with EU/UK and India privacy input) | All questions in section 3 | Pending (#1321) |
| Tax adviser (NZ) | Q8 | Pending (#1320) |

Once the review is done, record the date and reviewer in this directory (#1321).
