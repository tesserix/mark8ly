// Route addresses bypass /_next/image: the optimiser fetches local srcs with no
// headers, so /media/* could not resolve host -> store behind it.
export default function imageLoader({
  src,
  width,
  quality,
}: {
  src: string;
  width: number;
  quality?: number;
}): string {
  if (src.startsWith("/media/")) return `${src}?w=${width}`;
  return `/_next/image?url=${encodeURIComponent(src)}&w=${width}&q=${quality ?? 75}`;
}
