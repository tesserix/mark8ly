"use client";

// next/image for product and mockup media. A client component so server pages can use it:
// a loader function cannot cross the server -> client boundary as a prop.
import Image, { type ImageProps } from "next/image";

import { isMediaRoute, mediaLoader } from "@/lib/media-image";

export function ProductImage(props: ImageProps) {
  return <Image {...props} loader={isMediaRoute(props.src) ? mediaLoader : props.loader} />;
}
