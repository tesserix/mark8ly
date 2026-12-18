import { MailLink } from "@repo/ui/mail-link";
import {
  MarketingPage,
  PageHero,
  Prose,
} from "@/components/marketing/primitives";

export const metadata = {
  title: "Sub-processors",
  description:
    "The vendors Mark8ly uses to run the service. Purpose, data category, location, and transfer mechanism for each.",
  alternates: { canonical: "/sub-processors" },
};

interface SubProcessor {
  vendor: string;
  purpose: string;
  data: string;
  location: string;
  transfer: string;
}

const SUB_PROCESSORS: ReadonlyArray<SubProcessor> = [
  {
    vendor: "Amazon Web Services",
    purpose: "Hosting and compute (AWS Lambda, Amazon ECS on Fargate), Amazon RDS for PostgreSQL, Amazon S3 (media and files), Amazon CloudFront (content delivery), Amazon Cognito (sign-in), Amazon SES (backup transactional email), AWS Systems Manager Parameter Store with AWS KMS (secrets), Amazon Route 53 (DNS for AWS-hosted domains), Amazon CloudWatch (logs)",
    data: "All customer and merchant data at rest, sign-in credentials, transactional email recipients and content, application logs",
    location: "ap-south-1 (Mumbai, India); cached public pages and images are served from CloudFront edge locations worldwide",
    transfer: "Standard Contractual Clauses via the AWS Data Processing Addendum; UK and Swiss addenda where required",
  },
  {
    vendor: "Google LLC (Sign in with Google)",
    purpose: "Optional sign-in with a Google account",
    data: "The sign-in request; Google returns the user's verified email address and name to Mark8ly",
    location: "Global (Google infrastructure)",
    transfer: "Standard Contractual Clauses via Google DPA",
  },
  {
    vendor: "Cloudflare",
    purpose: "DNS for mark8ly.com (DNS only: web traffic goes straight to Amazon CloudFront and does not pass through Cloudflare)",
    data: "DNS lookups for mark8ly.com host names",
    location: "Global edge network",
    transfer: "Standard Contractual Clauses via Cloudflare DPA",
  },
  {
    vendor: "Stripe",
    purpose: "Payment processing, fraud detection",
    data: "Payment method details, billing address, transaction metadata — Mark8ly does not store full card numbers",
    location: "Global (Stripe regional processing)",
    transfer: "Standard Contractual Clauses; PCI DSS Level 1",
  },
  {
    vendor: "Razorpay",
    purpose: "Payment processing for Indian merchants and customers",
    data: "Payment method details, billing address, transaction metadata",
    location: "India",
    transfer: "Domestic (within India); DPDP-aligned",
  },
  {
    vendor: "Resend",
    purpose: "Transactional email delivery (receipts, invites, sign-in and password reset codes)",
    data: "Recipient email, message content, delivery status",
    location: "United States (primary processing)",
    transfer: "Standard Contractual Clauses via Resend DPA",
  },
  {
    vendor: "Expo (650 Industries, Inc.)",
    purpose: "Push notification relay for the Mark8ly Admin mobile app: Mark8ly sends each notification to Expo, which passes it to Apple or Google for delivery",
    data: "Device push tokens and notification content (for example “New order received” with the order number)",
    location: "United States",
    transfer: "Standard Contractual Clauses via Expo DPA",
  },
  {
    vendor: "Firebase Cloud Messaging",
    purpose: "Push notification delivery to the Mark8ly Admin app on Android",
    data: "Device tokens, notification payloads (not typically Personal Data)",
    location: "Global (Google infrastructure)",
    transfer: "Standard Contractual Clauses via Google DPA",
  },
  {
    vendor: "Apple",
    purpose: "Push notification delivery to the Mark8ly Admin app on iOS (Apple Push Notification service); optional Sign in with Apple in that app",
    data: "Device tokens, notification payloads; for Sign in with Apple, Apple returns the user's verified email address and, the first time, their name",
    location: "Global (Apple infrastructure)",
    transfer: "Standard Contractual Clauses via Apple terms",
  },
  {
    vendor: "GitHub",
    purpose: "Source control, CI/CD, container registry (GHCR)",
    data: "Source code, build metadata, container images — no customer data",
    location: "United States",
    transfer: "Standard Contractual Clauses via GitHub DPA",
  },
  {
    vendor: "PostHog",
    purpose: "Product analytics for mark8ly.com, merchant admin, storefronts and the Mark8ly Admin mobile app: page views, sign-up and setup steps, campaign (UTM) attribution, page-speed measurements and uncaught website errors",
    data: "Page path and campaign tags (other URL parameters removed before sending), referrer, browser and device type, merchant account ID for signed-in merchants, store ID on storefronts. On the websites it is cookieless: nothing is stored in the visitor's browser; the IP address is used only for a daily-rotating anonymous hash and is not stored. The mobile app keeps an anonymous analytics ID on the device. No names, emails, order or payment data.",
    location: "European Union (AWS eu-central-1, Frankfurt)",
    transfer: "Processed in the EU; Standard Contractual Clauses via PostHog DPA",
  },
  {
    vendor: "Sentry (Functional Software, Inc.)",
    purpose: "Crash reporting for the Mark8ly Admin mobile app",
    data: "Crash and error reports: error message and stack trace, app version, device model and operating system. The app does not attach names, emails, request headers or cookies (sendDefaultPii is off).",
    location: "European Union (Germany)",
    transfer: "Processed in the EU; Standard Contractual Clauses via Sentry DPA",
  },
];

export default function SubProcessorsPage() {
  return (
    <MarketingPage>
      <PageHero
        eyebrow="Last updated · 17 December 2026"
        title={<>Sub-processors.</>}
        lede="The vendors we use to run Mark8ly, what they do, and where your data sits."
      />

      <Prose>
        <p>
          A <strong>sub-processor</strong> is a third party that processes
          personal data on our behalf to help us provide the service. We keep
          this list short on purpose and review it whenever we onboard a new
          vendor.
        </p>

        <h2>1. Current sub-processors</h2>
        <div style={{ overflowX: "auto" }}>
          <table
            style={{
              width: "100%",
              borderCollapse: "collapse",
              margin: "1.5rem 0",
              fontSize: "0.9375rem",
            }}
          >
            <thead>
              <tr>
                <th style={{ textAlign: "left", padding: "0.75rem 0.5rem", borderBottom: "1px solid var(--border-subtle, #e5e4e0)" }}>Vendor</th>
                <th style={{ textAlign: "left", padding: "0.75rem 0.5rem", borderBottom: "1px solid var(--border-subtle, #e5e4e0)" }}>Purpose</th>
                <th style={{ textAlign: "left", padding: "0.75rem 0.5rem", borderBottom: "1px solid var(--border-subtle, #e5e4e0)" }}>Data</th>
                <th style={{ textAlign: "left", padding: "0.75rem 0.5rem", borderBottom: "1px solid var(--border-subtle, #e5e4e0)" }}>Location</th>
                <th style={{ textAlign: "left", padding: "0.75rem 0.5rem", borderBottom: "1px solid var(--border-subtle, #e5e4e0)" }}>Transfer</th>
              </tr>
            </thead>
            <tbody>
              {SUB_PROCESSORS.map((sp) => (
                <tr key={sp.vendor}>
                  <td style={{ padding: "0.75rem 0.5rem", verticalAlign: "top", borderBottom: "1px solid var(--border-subtle, #eee)" }}>
                    <strong>{sp.vendor}</strong>
                  </td>
                  <td style={{ padding: "0.75rem 0.5rem", verticalAlign: "top", borderBottom: "1px solid var(--border-subtle, #eee)" }}>
                    {sp.purpose}
                  </td>
                  <td style={{ padding: "0.75rem 0.5rem", verticalAlign: "top", borderBottom: "1px solid var(--border-subtle, #eee)" }}>
                    {sp.data}
                  </td>
                  <td style={{ padding: "0.75rem 0.5rem", verticalAlign: "top", borderBottom: "1px solid var(--border-subtle, #eee)" }}>
                    {sp.location}
                  </td>
                  <td style={{ padding: "0.75rem 0.5rem", verticalAlign: "top", borderBottom: "1px solid var(--border-subtle, #eee)" }}>
                    {sp.transfer}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>

        <h2>2. Primary processing region</h2>
        <p>
          Mark8ly runs on Amazon Web Services in{" "}
          <strong>ap-south-1 (Mumbai)</strong>. Customer data at rest —
          databases and object storage — lives in Mumbai by default. Some sub-processors above (payment
          providers, email delivery, push notifications, source control,
          analytics, crash reporting) are hosted elsewhere; their entries above name the region.
        </p>

        <h2>3. Transfer mechanisms</h2>
        <p>
          Where personal data is transferred out of the European Economic
          Area, the United Kingdom, or another region with data-transfer
          restrictions, we rely on the EU Standard Contractual Clauses
          (together with the UK International Data Transfer Addendum where
          applicable) signed with each sub-processor. Some vendors
          additionally qualify under adequacy decisions. Indian transfers
          honour the Digital Personal Data Protection Act, 2023 where
          applicable.
        </p>

        <h2>4. Change notification</h2>
        <p>
          We commit to updating this page at least{" "}
          <strong>fourteen days</strong> before onboarding a new sub-processor
          or materially changing how an existing one is used. Merchants who
          have signed our Data Processing Addendum may subscribe to change
          notifications by emailing{" "}
          <MailLink email="privacy@mark8ly.com" /> with
          the subject line &ldquo;sub-processor updates&rdquo;.
        </p>
        <p>
          Merchants who object to a new sub-processor may terminate the
          affected part of the service without penalty per the{" "}
          <a href="/dpa">Data Processing Addendum</a>.
        </p>

        <h2>5. Contact</h2>
        <ul>
          <li>
            <strong>Privacy / DPA questions:</strong>{" "}
            <MailLink email="privacy@mark8ly.com" />
          </li>
          <li>
            <strong>Data protection officer:</strong>{" "}
            <MailLink email="dpo@mark8ly.com" />
          </li>
        </ul>

        <h2>6. About Tesserix</h2>
        <p>
          Mark8ly is a product of <strong>Tesserix Pty Ltd</strong> (ACN 694
          070 865, ABN 59 694 070 865), registered in New South Wales,
          Australia.
        </p>
      </Prose>
    </MarketingPage>
  );
}
