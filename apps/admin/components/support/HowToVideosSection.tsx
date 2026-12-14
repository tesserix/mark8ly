import Link from "next/link";
import type { HowToVideo } from "@repo/ui/howto";

import { HowToVideoList } from "./HowToVideoList";

/** Help Center teaser: the first three recorded videos; nothing until one is recorded. */
export function HowToVideosSection({ videos }: { videos: HowToVideo[] }) {
  if (videos.length === 0) return null;
  return (
    <section>
      <div className="flex items-baseline justify-between gap-4">
        <h2 className="font-serif text-2xl font-medium text-foreground">How-to videos</h2>
        <Link href="/support/help/videos" className="text-sm text-[color:var(--moss-700)] hover:underline">
          See all videos &rarr;
        </Link>
      </div>
      <div className="mt-6">
        <HowToVideoList videos={videos.slice(0, 3)} />
      </div>
    </section>
  );
}
