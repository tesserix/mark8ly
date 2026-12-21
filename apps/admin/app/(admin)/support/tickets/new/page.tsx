import { noAccess } from "@/components/layout/NoAccess";
import { getServerSessionContext } from "@/lib/auth/serverSession";
import { TicketCreateForm } from "@/components/support/TicketCreateForm";

export default async function NewTicketPage({
  searchParams,
}: {
  searchParams: Promise<{ type?: string }>;
}) {
  const denied = await noAccess("/support/tickets/new");
  if (denied) return denied;

  await getServerSessionContext();
  const feature = (await searchParams).type === "feature";

  return (
    <div className="space-y-8">
      <header className="space-y-3">
        <p className="eyebrow">Support</p>
        <h1 className="font-serif text-5xl font-medium tracking-tight text-foreground">
          {feature ? "Suggest a feature" : "New ticket"}
        </h1>
        <p className="max-w-xl text-base leading-7 text-foreground-secondary">
          {feature
            ? "Tell us what would make Mark8ly work better for your store. Our team reads every request and replies here."
            : "Describe your issue and our support team will get back to you as soon as possible."}
        </p>
      </header>

      <TicketCreateForm kind={feature ? "feature_request" : "support"} />
    </div>
  );
}
