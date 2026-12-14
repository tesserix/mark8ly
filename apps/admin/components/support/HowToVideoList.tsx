"use client";

import { useState } from "react";
import { Dialog } from "@tesserix/web";
import { minutesOnly, videoUrl, type HowToVideo } from "@repo/ui/howto";

import { HowToVideoDialog } from "./HowToVideoDialog";

/** Cards for how-to videos; a card opens the shared dialog. No <video> exists until one is opened. */
export function HowToVideoList({ videos }: { videos: HowToVideo[] }) {
  const [openId, setOpenId] = useState<string | null>(null);
  if (videos.length === 0) {
    return <p className="text-sm text-foreground-secondary">Videos are on their way.</p>;
  }
  // The videos are served by the marketing site of the same stage.
  const base = process.env.NEXT_PUBLIC_MARKETING_URL || "https://mark8ly.com";
  const open = videos.find((v) => v.id === openId);

  return (
    <>
      <ul className="grid gap-6 sm:grid-cols-2 lg:grid-cols-3" role="list">
        {videos.map((v) => (
          <li key={v.id}>
            <button
              type="button"
              onClick={() => setOpenId(v.id)}
              className="group block w-full space-y-3 rounded-md text-left focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)]"
            >
              {/* eslint-disable-next-line @next/next/no-img-element -- poster from another origin; next/image adds nothing */}
              <img
                src={videoUrl(base, v.id, "jpg")}
                alt=""
                loading="lazy"
                className="aspect-video w-full rounded-md bg-paper-100 object-cover"
              />
              <span className="block text-base font-medium text-foreground group-hover:text-[color:var(--moss-700)]">
                {v.title}
              </span>
              <span data-testid="length" className="block text-xs text-foreground-tertiary">{minutesOnly(v.seconds)}</span>
              <span className="block text-sm text-foreground-secondary">{v.summary}</span>
            </button>
          </li>
        ))}
      </ul>
      <Dialog open={!!open} onOpenChange={(o) => !o && setOpenId(null)}>
        {open && <HowToVideoDialog video={open} base={base} />}
      </Dialog>
    </>
  );
}
