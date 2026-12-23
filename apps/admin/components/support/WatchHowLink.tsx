"use client";

import { useState } from "react";
import { CirclePlay } from "lucide-react";
import { Dialog, DialogTrigger } from "@tesserix/web";
import {
  minutesLabel,
  videoFor,
  videoForChecklistKey,
  type HowToPlacement,
} from "@repo/ui/howto";

import { HowToVideoDialog } from "./HowToVideoDialog";

type WatchHowLinkProps = { placement: HowToPlacement } | { checklistKey: string };

/** "Watch how · N min" button that opens a how-to video; renders nothing until that video is recorded. */
export function WatchHowLink(props: WatchHowLinkProps) {
  const [open, setOpen] = useState(false);
  const video = "placement" in props ? videoFor(props.placement) : videoForChecklistKey(props.checklistKey);
  if (!video) return null;
  // Same origin: prebuild copies the files in, so the CSP and caption CORS need nothing extra.
  const base = "";

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger className="inline-flex items-center gap-2 rounded-md text-xs font-medium text-[color:var(--moss-700)] hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)]">
        <CirclePlay aria-hidden className="h-4 w-4 shrink-0" />
        {minutesLabel(video.seconds)}
      </DialogTrigger>
      {open && <HowToVideoDialog video={video} base={base} />}
    </Dialog>
  );
}
