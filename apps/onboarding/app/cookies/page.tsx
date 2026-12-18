import { MailLink } from "@repo/ui/mail-link";
import {
  MarketingPage,
  PageHero,
  Prose,
} from "@/components/marketing/primitives";

export const metadata = {
  title: "Cookies",
  description:
    "How Mark8ly uses cookies. Categories, third-party cookies, and how to opt out. Plain-language, no dark patterns.",
  alternates: { canonical: "/cookies" },
};

export default function CookiePolicyPage() {
  return (
    <MarketingPage>
      <PageHero
        eyebrow="Last updated · 17 December 2026"
        title={<>Cookies.</>}
        lede="The small text files we use, why, and how to turn them off."
      />

      <Prose>
        <p>
          A cookie is a small text file a website stores in your browser to
          remember something about you — that you&rsquo;re signed in, which
          currency you prefer, whether you&rsquo;ve seen a particular prompt
          before. We use cookies for a small number of specific purposes,
          described below.
        </p>

        <h2>1. Categories we use</h2>

        <h3>Strictly necessary</h3>
        <p>
          These cookies are required for Mark8ly to work. They keep you
          signed in, protect sign-in, and hold your cart while you check
          out. They cannot be disabled without breaking the service.
        </p>
        <ul>
          <li><strong>Session</strong> — identifies your signed-in session: a Mark8ly session cookie for sellers, and a store session cookie for shoppers. Both are first-party cookies set by Mark8ly.</li>
          <li><strong>Google sign-in</strong> — a short-lived cookie (about 10 minutes) that protects the round trip to Google when you choose Sign in with Google</li>
          <li><strong>Sign-in check</strong> — a short-lived cookie (about 5 minutes) that carries a seller through the second sign-in step, such as an authenticator code</li>
          <li><strong>Cart</strong> — on a store, an identifier for your cart (up to 72 hours) that holds stock and any personalisation uploads while you check out. The cart&rsquo;s contents are kept in your browser&rsquo;s local storage.</li>
        </ul>

        <h3>Functional</h3>
        <p>
          These cookies remember preferences that make the experience
          smoother. You can disable them in your browser; the service will
          still work but will feel less tailored.
        </p>
        <ul>
          <li><strong>Preferences</strong> — language, region, currency</li>
          <li><strong>UI state</strong> — remembered dashboard layout and dismissed prompts</li>
          <li><strong>Referral</strong> — on a store, if you arrive through a referral link, the referral code is remembered for 30 days so the referral can be credited when you create an account</li>
        </ul>

        <h3>Analytics</h3>
        <p>
          We do not use analytics cookies. Our product analytics
          (PostHog, hosted in the EU) runs in cookieless mode on our
          websites and on stores: it stores nothing in your browser and
          counts visits with an anonymous identifier that changes every day.
          Because nothing is stored on your device, there is no analytics
          cookie to consent to.
        </p>
        <p>
          On mark8ly.com we keep one small first-party record in your
          browser&rsquo;s local storage: the campaign link that brought you
          here (its UTM tags, the page you landed on and the referring site,
          with any other URL parameters removed). It is sent with your
          sign-up so we can tell which campaign led to it and holds no
          personal details. After 90 days it is no longer used, and your
          next visit replaces it with a fresh record. You can remove it at
          any time by clearing site data for mark8ly.com in your browser.
        </p>

        <h2>2. Third-party cookies</h2>
        <p>
          Some cookies are set by services that run on our behalf. We keep
          this list short and review it when a new vendor is added.
        </p>
        <ul>
          <li><strong>Stripe</strong> — when you reach a checkout page powered by Stripe, Stripe sets its own cookies for fraud detection. Stripe&rsquo;s cookie policy applies in that context.</li>
        </ul>

        <h2>3. How to opt out</h2>
        <p>
          You can block or delete cookies in your browser settings. The
          instructions differ by browser:
        </p>
        <ul>
          <li><strong>Chrome</strong> — Settings → Privacy and security → Cookies and other site data</li>
          <li><strong>Firefox</strong> — Settings → Privacy &amp; Security → Cookies and Site Data</li>
          <li><strong>Safari</strong> — Settings → Privacy → Manage Website Data</li>
          <li><strong>Edge</strong> — Settings → Cookies and site permissions → Cookies and site data</li>
        </ul>
        <p>
          Blocking strictly-necessary cookies will prevent you from signing
          in to Mark8ly.
        </p>

        <h2>4. Consent posture</h2>
        <p>
          Strictly-necessary cookies are set without consent because the
          service cannot run without them. We set no analytics cookies (see
          above). If we ever introduce one, we will ask for consent first
          where applicable law (GDPR, UK GDPR, ePrivacy Directive) requires
          it. Functional cookies ride on your continued use of the service.
        </p>

        <h2>5. Changes</h2>
        <p>
          When we add or remove a cookie in a way that affects you, we update
          this page and note it in the change log. For material changes we
          also announce it in-app.
        </p>

        <h2>6. Contact</h2>
        <p>
          Questions about cookies: email{" "}
          <MailLink email="privacy@mark8ly.com" />.
        </p>

        <h2>7. About Tesserix</h2>
        <p>
          Mark8ly is a product of <strong>Tesserix Pty Ltd</strong> (ACN 694
          070 865, ABN 59 694 070 865), registered in New South Wales,
          Australia. Primary processing region: ap-south-1 (Mumbai).
        </p>
      </Prose>
    </MarketingPage>
  );
}
