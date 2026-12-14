"use client";

import dynamic from "next/dynamic";
import { DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@tesserix/web";
import type { HowToVideo } from "@repo/ui/howto";

// Loaded only once a dialog opens, so pages that merely show the link don't ship the player.
const HowToPlayer = dynamic(() => import("@repo/ui/howto").then((m) => m.HowToPlayer), { ssr: false });

/** Body of a how-to video dialog; render inside a @tesserix/web <Dialog>. */
export function HowToVideoDialog({ video, base }: { video: HowToVideo; base: string }) {
  return (
    <DialogContent size="lg" showCloseButton>
      <DialogHeader>
        <DialogTitle className="font-serif text-lg text-foreground">{video.title}</DialogTitle>
      </DialogHeader>
      <HowToPlayer video={video} base={base} autoPlay className="aspect-video w-full rounded-md bg-black" />
      <DialogDescription className="text-sm text-foreground-secondary">{video.summary}</DialogDescription>
    </DialogContent>
  );
}
