import { MailLink } from "@repo/ui/mail-link";
import {
  MarketingPage,
  PageHero,
  Prose,
} from "@/components/marketing/primitives";

// Reached from partner outreach only while the programme signs its first
// agencies; not in the sitemap or footer, and kept out of search until then.
export const metadata = {
  title: "Agency partners",
  description:
    "The Mark8ly Agency Partner Programme: a longer free trial for your clients, a free store for your studio, and help with your first client.",
  alternates: { canonical: "/partners" },
  robots: { index: false, follow: false },
};

export default function PartnersPage() {
  return (
    <MarketingPage>
      <PageHero
        eyebrow="Agency Partner Programme · December 2026"
        title={<>Partner with Mark8ly.</>}
        lede="For studios and freelancers who build brands for independent sellers. Set your clients up with their own store, give them a longer start with your partner code, and keep billing for your work."
      />

      <Prose>
        <h2>What you get</h2>
        <ul>
          <li>
            <strong>Your own partner code and link</strong>, for example{" "}
            <code>mark8ly.com/onboarding?promo=YOURCODE</code>. Clients who
            sign up with it get 30 extra days of free trial on top of the
            standard 90.
          </li>
          <li>
            <strong>Your work stays yours.</strong> You set your own prices
            and bill clients directly. We don&rsquo;t take a cut.
          </li>
          <li>
            <strong>A free store for your studio</strong>, for demos and
            practice builds, for as long as you&rsquo;re a partner.
          </li>
          <li>
            <strong>Help with your first client.</strong> We&rsquo;ll set up
            your first client&rsquo;s store alongside you, at no cost.
          </li>
          <li>
            <strong>No fee to join</strong> and no targets to hit.
          </li>
        </ul>
        <p>
          We don&rsquo;t pay commission or referral fees.
        </p>
        <p>
          To join, email <MailLink email="partners@mark8ly.com" /> with your
          studio&rsquo;s name and website, and we&rsquo;ll send your code.
        </p>

        <h2>Programme terms</h2>
        <p>
          The programme is run by <strong>Tesserix Pty Ltd</strong> (ABN 59
          694 070 865) of New South Wales, Australia (&ldquo;we&rdquo;). These
          terms apply to an agency, studio or freelancer that joins it
          (&ldquo;you&rdquo;).
        </p>

        <h3>Partner codes</h3>
        <ul>
          <li>
            A code&rsquo;s benefit applies to a store when the store signs up
            with your code or your link.
          </li>
          <li>
            The store owner creates and owns their account. You can build and
            run it for them with their permission.
          </li>
          <li>
            We can change what a code gives new signups with 30 days&rsquo;
            notice by email. Stores that already signed up keep what they
            were given.
          </li>
        </ul>

        <h3>Your studio store</h3>
        <ul>
          <li>
            One store per partner, for your own demos and practice builds.
            It isn&rsquo;t for running a client&rsquo;s business or for
            reselling.
          </li>
          <li>
            It stays free while you&rsquo;re a partner. If you leave, we&rsquo;ll
            give you 30 days to export it or move it onto a paid plan.
          </li>
        </ul>

        <h3>Your work with clients</h3>
        <ul>
          <li>
            We don&rsquo;t build custom features or integrations for partners
            at this stage. Support for the stores comes through our normal
            channels.
          </li>
          <li>
            Describe Mark8ly accurately: no promises we haven&rsquo;t made,
            and say you&rsquo;re a partner when you recommend us.
          </li>
          <li>
            Promote your link in ways that follow spam and privacy laws. No
            unsolicited bulk email, no buying ads on the Mark8ly name, and no
            fake reviews.
          </li>
        </ul>

        <h3>Ending</h3>
        <ul>
          <li>Either side can leave at any time by email.</li>
          <li>
            If a partner breaks these terms (for example spam, fake signups
            or misleading claims), we can end the partnership and deactivate
            their code straight away.
          </li>
        </ul>
        <p>
          The stores themselves remain under our{" "}
          <a href="/terms">Terms of service</a>. Questions:{" "}
          <MailLink email="partners@mark8ly.com" />.
        </p>
      </Prose>
    </MarketingPage>
  );
}
