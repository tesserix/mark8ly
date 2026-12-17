import { MailLink } from "@repo/ui/mail-link";
import {
  MarketingPage,
  PageHero,
  Prose,
} from "@/components/marketing/primitives";

export const metadata = {
  title: "Security",
  description:
    "How Mark8ly protects your data. Encryption, access controls, infrastructure, secure SDLC, incident response, and responsible disclosure.",
  alternates: { canonical: "/security" },
};

export default function SecurityPage() {
  return (
    <MarketingPage>
      <PageHero
        eyebrow="Last updated · 17 December 2026"
        title={<>Security.</>}
        lede="How we protect your store, your customers&rsquo; data, and ourselves. Concrete, not buzzwords."
      />

      <Prose>
        <p>
          We treat security as a product feature, not a checkbox. This page
          describes what we actually do today. Where a control is aspirational
          or still being rolled out, we say so plainly.
        </p>

        <h2>1. Encryption</h2>
        <ul>
          <li><strong>In transit:</strong> TLS 1.2 or higher on every public endpoint.</li>
          <li><strong>At rest:</strong> the Amazon RDS for PostgreSQL database and Amazon S3 file storage are encrypted at rest; files in S3 use AES-256.</li>
          <li><strong>Secrets:</strong> Stored in AWS Systems Manager Parameter Store, encrypted with AWS KMS. No secrets live in source code or container images.</li>
        </ul>

        <h2>2. Access controls</h2>
        <ul>
          <li>Least-privilege IAM roles for each service on AWS, and least-privilege access in the application layer</li>
          <li>Multi-factor authentication required for every staff account with production access</li>
          <li>Changes to our AWS accounts are recorded by AWS CloudTrail</li>
          <li>Roles and permissions inside the product are checked on the server for every request</li>
          <li>End-user authentication is handled by Amazon Cognito — passwords are stored and checked by Cognito, not by Mark8ly. Sign in with Google, Sign in with Apple (in the iOS Mark8ly Admin app) and passkeys are also offered; Mark8ly keeps only a passkey&rsquo;s public key, never a private key.</li>
        </ul>

        <h2>3. Infrastructure</h2>
        <ul>
          <li>Amazon Web Services: AWS Lambda and Amazon ECS on Fargate for compute</li>
          <li>Amazon RDS for PostgreSQL for relational data, encrypted at rest</li>
          <li>Amazon S3 for media and files, encrypted at rest (AES-256)</li>
          <li>Amazon CloudFront for content delivery, serving cached public pages and images from edge locations worldwide</li>
          <li>AWS WAF in front of Amazon CloudFront and the Amazon Cognito sign-in pages, with AWS Shield Standard DDoS protection</li>
          <li>Cloudflare provides DNS for mark8ly.com only; web traffic does not pass through it</li>
          <li>Primary processing region: <strong>ap-south-1 (Mumbai)</strong></li>
        </ul>

        <h2>4. Secure development lifecycle</h2>
        <ul>
          <li>Every change lands through a pull request that must pass the required CI checks; no direct pushes to the main branch</li>
          <li>Dependency and vulnerability scanning in CI</li>
          <li>No long-lived cloud keys — deploys run from GitHub Actions using short-lived AWS credentials obtained through OpenID Connect</li>
        </ul>

        <h2>5. Logging and monitoring</h2>
        <p>
          Application logs are centralised in Amazon CloudWatch. Crash
          reports from the Mark8ly Admin mobile app go to Sentry (EU), without
          names, emails, request headers or cookies.
        </p>

        <h2>6. Incident response</h2>
        <p>
          When a security incident affects customer data, we commit to
          notifying affected customers and regulators (where required by
          applicable law) within <strong>72 hours</strong> of becoming aware.
          Our incident-response runbook covers detection, containment,
          eradication, recovery, and post-incident review. We&rsquo;re always
          happy to walk through the runbook with enterprise customers under
          NDA.
        </p>

        <h2>7. Vulnerability disclosure</h2>
        <p>
          If you think you&rsquo;ve found a security vulnerability, please
          tell us. Email{" "}
          <MailLink email="security@mark8ly.com" /> with
          a description, reproduction steps, and — if you know — the impact.
        </p>
        <ul>
          <li>We acknowledge every report within <strong>72 hours</strong></li>
          <li>We give credit to reporters (with permission) in a public thanks page, coming soon</li>
          <li>We do not pursue legal action against researchers acting in good faith under the safe harbour described below</li>
        </ul>
        <p>
          <strong>Safe harbour:</strong> testing that stays within documented
          scope, avoids degradation of service, avoids accessing or
          modifying data that is not your own, and is promptly disclosed to
          us will be treated as authorised for the purposes of both the law
          and our Terms of Service.
        </p>

        <h2>8. Data residency and transfers</h2>
        <p>
          Customer data at rest is stored in ap-south-1 (Mumbai). Cached
          copies of public pages and images are served from Amazon
          CloudFront edge locations worldwide. Some
          third-party sub-processors — for payments, email delivery, source
          control, push notifications, analytics, and crash reporting — are
          hosted elsewhere. See{" "}
          <a href="/sub-processors">/sub-processors</a> for the full list and
          transfer mechanisms.
        </p>

        <h2>9. Compliance posture</h2>
        <p>
          Mark8ly is <strong>not yet certified</strong> against SOC 2 or ISO
          27001. We&rsquo;re working toward a SOC 2 Type I engagement and
          will update this page when it completes. We align to the
          Australian Privacy Principles (APPs), GDPR, UK GDPR, CCPA/CPRA,
          and the Digital Personal Data Protection Act, 2023 of India. See
          our <a href="/privacy">Privacy policy</a> and{" "}
          <a href="/dpa">Data Processing Addendum</a> for details.
        </p>
        <p>
          Card payments are handled exclusively by Stripe and Razorpay;
          Mark8ly does not store full card numbers. PCI DSS obligations for
          payment data sit with those processors.
        </p>

        <h2>10. Contact</h2>
        <ul>
          <li>
            <strong>Vulnerability reports:</strong>{" "}
            <MailLink email="security@mark8ly.com" />
          </li>
          <li>
            <strong>Privacy &amp; DPA:</strong>{" "}
            <MailLink email="privacy@mark8ly.com" />
          </li>
          <li>
            <strong>General legal:</strong>{" "}
            <MailLink email="legal@mark8ly.com" />
          </li>
        </ul>

        <h2>11. About Tesserix</h2>
        <p>
          Mark8ly is a product of <strong>Tesserix Pty Ltd</strong> (ACN 694
          070 865, ABN 59 694 070 865), registered in New South Wales,
          Australia.
        </p>
      </Prose>
    </MarketingPage>
  );
}
