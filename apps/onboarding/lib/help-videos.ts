import { videoUrl, type HowToVideo } from "@repo/ui/howto";

const SITE_URL = "https://mark8ly.com";

/** One schema.org VideoObject per video, for the /help page's JSON-LD. */
export function helpVideoJsonLd(videos: readonly HowToVideo[]) {
  return videos.map((v) => ({
    "@context": "https://schema.org",
    "@type": "VideoObject",
    name: v.title,
    description: v.summary,
    thumbnailUrl: videoUrl(SITE_URL, v.id, "jpg"),
    contentUrl: videoUrl(SITE_URL, v.id, "mp4"),
    duration: `PT${v.seconds}S`,
    // Omitted rather than invalid when the catalogue has no upload date.
    ...(v.uploaded ? { uploadDate: v.uploaded } : {}),
  }));
}
