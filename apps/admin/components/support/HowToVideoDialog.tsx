"use client";

import dynamic from "next/dynamic";
import { DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@tesserix/web";
import type { HowToVideoProps } from "@repo/ui/howto";

// The barrel's HowToVideo component export shadows the HowToVideo type, so take it from the props.
type Video = HowToVideoProps["video"];

// Loaded only once a dialog opens, so pages that merely show the link don't ship the player.
const HowToVideo = dynamic(() => import("@repo/ui/howto").then((m) => m.HowToVideo), { ssr: false });

/** Body of a how-to video dialog; render inside a @tesserix/web <Dialog>. */
export function HowToVideoDialog({ video, base }: { video: Video; base: string }) {
  return (
    <DialogContent size="lg">
      <DialogHeader>
        <DialogTitle className="font-serif text-lg text-foreground">{video.title}</DialogTitle>
      </DialogHeader>
      <HowToVideo video={video} base={base} autoPlay className="aspect-video w-full rounded-md bg-black" />
      <DialogDescription className="text-sm text-foreground-secondary">{video.summary}</DialogDescription>
    </DialogContent>
  );
}
