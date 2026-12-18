import { MailLink } from "@repo/ui/mail-link";

import { MarketingPage, PageHero, Prose } from "@/components/marketing/primitives";

export const metadata = {
  title: "Privacy for shoppers",
  description:
    "How your information is handled when you buy from a shop built on Mark8ly: who is responsible, what is collected, cookieless analytics, and how to use your rights.",
  alternates: { canonical: "/shopper-privacy" },
};

// Linked from every storefront footer. Sellers are the controllers of their
// shoppers' data and Mark8ly processes it for them (see /dpa), so this notice
// explains that split and what the platform itself does on the shop.
export default function ShopperPrivacyPage() {
  return (
    <MarketingPage>
      <PageHero
        eyebrow="Last updated · 17 December 2026"
        title={<>Privacy for shoppers.</>}
        lede="You bought from, or are browsing, a shop built on Mark8ly. Here is who looks after your information and what happens to it."
      />

      <Prose>
        <h2>1. Who is responsible</h2>
        <p>
          The shop is run by an independent seller. The seller decides how
          your order information is used and is responsible for it (the
          &ldquo;controller&rdquo;). Any privacy policy the seller has
          published is linked in the shop&rsquo;s footer.
        </p>
        <p>
          Mark8ly provides the shop software. We process your information on
          the seller&rsquo;s behalf under our{" "}
          <a href="/dpa">Data processing agreement</a>. Mark8ly is a product
          of <strong>Tesserix Pty Ltd</strong> (ACN 694 070 865), New South
          Wales, Australia.
        </p>

        <h2>2. What is collected</h2>
        <ul>
          <li>
            <strong>When you order:</strong> your name, email, phone number
            where the shop asks for it, delivery and billing address, and
            what you bought.
          </li>
          <li>
            <strong>If you create an account:</strong> your email, sign-in
            details and order history with that shop.
          </li>
          <li>
            <strong>Payments:</strong> card, UPI and wallet details go
            straight to the payment provider the seller uses (Stripe or
            Razorpay). The shop never sees or stores your full card number.
          </li>
          <li>
            <strong>Messages</strong> you send the seller through the shop,
            and any reviews you post.
          </li>
        </ul>

        <h2>3. How it is used</h2>
        <ul>
          <li>To take, pay for and deliver your order</li>
          <li>To send order emails such as receipts and shipping updates</li>
          <li>To handle returns, refunds and questions</li>
          <li>To keep the sales records the law requires</li>
          <li>To protect the shop and you from fraud and abuse</li>
        </ul>
        <p>
          You only get marketing emails from a seller if you agreed to them,
          and every one has an unsubscribe link.
        </p>

        <h2>4. Analytics and cookies</h2>
        <p>
          The shop counts visits and actions, such as pages viewed, items
          added to the cart and checkout steps, to give the seller
          statistics and to keep the service working. This runs on PostHog
          (EU) <strong>without cookies or browser storage</strong>: visitors
          are counted with an anonymous identifier that changes daily. It
          does not record what you type, and there are no session
          recordings.
        </p>
        <p>
          The shop keeps your cart in your browser&rsquo;s local storage and
          sets only the cookies it needs to work: one that identifies your
          cart while you check out, one for your session if you sign in, a
          short-lived one while you sign in with Google, and, if you
          arrived through a referral link, one that remembers the referral
          code for 30 days. See our <a href="/cookies">Cookie policy</a>.
        </p>

        <h2>5. Who it is shared with</h2>
        <ul>
          <li>The seller who runs the shop</li>
          <li>
            The delivery company the seller ships with: your name, address
            and phone number
          </li>
          <li>The payment provider that takes your payment</li>
          <li>
            Mark8ly&rsquo;s service providers, listed at{" "}
            <a href="/sub-processors">/sub-processors</a>
          </li>
        </ul>
        <p>
          <strong>Your information is never sold.</strong>
        </p>

        <h2>6. Where it is stored</h2>
        <p>
          Mark8ly stores shop data on Amazon Web Services in Mumbai
          (ap-south-1). Some service providers process it in other
          countries, with the safeguards described in our{" "}
          <a href="/privacy">Privacy policy</a> (section 6).
        </p>

        <h2>7. How long it is kept</h2>
        <p>
          The seller decides how long to keep your information, within what
          tax and consumer law requires for sales records. When a seller
          closes their shop, their data is deleted as our Data processing
          agreement sets out.
        </p>

        <h2>8. Your rights</h2>
        <p>
          You can ask to see, correct or delete your information, or object
          to how it is used. Contact the seller first: their details are in
          the shop.
        </p>
        <p>
          If you cannot reach them, email{" "}
          <MailLink email="privacy@mark8ly.com" /> with the shop&rsquo;s web
          address. We will pass your request on and help the seller answer
          it. You can also complain to your local data protection authority;
          in Australia that is the Office of the Australian Information
          Commissioner.
        </p>

        <h2>9. Changes</h2>
        <p>
          We update this notice when what happens on the shop changes. The
          date at the top shows the latest version.
        </p>
      </Prose>
    </MarketingPage>
  );
}
