"use client";

import { useState } from "react";
import { Dialog, DialogTrigger } from "@tesserix/web";
import {
  minutesLabel,
  videoFor,
  videoForChecklistKey,
  videoUrl,
  type HowToPlacement,
} from "@repo/ui/howto";

import { HowToVideoDialog } from "./HowToVideoDialog";

type WatchHowLinkProps = { placement: HowToPlacement } | { checklistKey: string };

/** "Watch how · N min" button that opens a how-to video; renders nothing until that video is recorded. */
export function WatchHowLink(props: WatchHowLinkProps) {
  const [open, setOpen] = useState(false);
  const video = "placement" in props ? videoFor(props.placement) : videoForChecklistKey(props.checklistKey);
  if (!video) return null;
  // The videos are served by the marketing site of the same stage.
  const base = process.env.NEXT_PUBLIC_MARKETING_URL || "https://mark8ly.com";

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger className="inline-flex items-center gap-2 rounded-md text-xs font-medium text-[color:var(--moss-700)] hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)]">
        {/* eslint-disable-next-line @next/next/no-img-element -- a 56px poster from another origin; next/image adds nothing */}
        <img
          src={videoUrl(base, video.id, "jpg")}
          alt=""
          loading="lazy"
          className="h-8 w-14 shrink-0 rounded object-cover"
        />
        {minutesLabel(video.seconds)}
      </DialogTrigger>
      {open && <HowToVideoDialog video={video} base={base} />}
    </Dialog>
  );
}
