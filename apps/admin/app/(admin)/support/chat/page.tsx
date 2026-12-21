import { redirect } from "next/navigation";
import { noAccess } from "@/components/layout/NoAccess";
import { publicConfig } from "@/lib/config";
import { SupportChat } from "@/components/support/SupportChat";
import { currentChatAction } from "./actions";

export const dynamic = "force-dynamic";

export default async function LiveChatPage() {
  if (!publicConfig.supportChatEnabled) redirect("/support/tickets");
  const denied = await noAccess("/support/chat");
  if (denied) return denied;

  const result = await currentChatAction();

  return (
    <div className="space-y-8">
      <header className="space-y-3">
        <p className="text-[11px] font-semibold uppercase tracking-[0.16em] text-foreground-tertiary">Support</p>
        <h1 className="font-serif text-5xl font-medium tracking-tight text-foreground">Live chat</h1>
        <p className="max-w-2xl text-base leading-7 text-foreground-secondary">
          Talk to the Tesserix team about your store, billing or anything that is not working. Conversations are kept for 30 days and
          close automatically after 30 minutes without a reply.
        </p>
      </header>
      {!result.ok ? (
        <p role="alert" className="text-sm text-foreground-secondary">Live chat is unavailable right now. Try again shortly, or file a ticket from Support.</p>
      ) : (
        <SupportChat initialChat={result.data.chat} initialMessages={result.data.messages} />
      )}
    </div>
  );
}
