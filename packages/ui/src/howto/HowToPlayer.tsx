import { videoUrl, type HowToVideo as Video } from "./videos"

export interface HowToPlayerProps {
  video: Video
  /** Origin serving /video/howto; "" for same-origin. */
  base: string
  /** Only when opened in a dialog. */
  autoPlay?: boolean
  className?: string
}

export function HowToPlayer({ video, base, autoPlay = false, className }: HowToPlayerProps) {
  return (
    <video
      controls
      playsInline
      preload="none"
      autoPlay={autoPlay}
      poster={videoUrl(base, video.id, "jpg")}
      className={className}
      aria-label={video.title}
    >
      <source src={videoUrl(base, video.id, "mp4")} type="video/mp4" />
      <track default kind="captions" srcLang="en" label="English" src={videoUrl(base, video.id, "vtt")} />
    </video>
  )
}
