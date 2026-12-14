import Link from "next/link";
import { recordedVideos } from "@repo/ui/howto";

import { noAccess } from "@/components/layout/NoAccess";
import { HowToVideoList } from "@/components/support/HowToVideoList";

export default async function HowToVideosPage() {
  const denied = await noAccess("/support/help/videos");
  if (denied) return denied;

  return (
    <div className="mx-auto w-full max-w-5xl space-y-10">
      <header className="space-y-4">
        <Link href="/support/help" className="text-sm text-[color:var(--moss-700)] hover:underline">
          &larr; Help Center
        </Link>
        <h1 className="font-serif text-5xl font-medium tracking-tight text-foreground">How-to videos</h1>
        <p className="max-w-2xl text-base leading-7 text-foreground-secondary">
          Short walkthroughs of the things you do most in your admin.
        </p>
      </header>
      <HowToVideoList videos={recordedVideos()} />
    </div>
  );
}
