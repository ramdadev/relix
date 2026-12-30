import { MaximizeIcon, PauseIcon, PlayIcon } from "lucide-react"
import { useRef, useState } from "react"

import { Button } from "@/components/ui/button"
import { Slider } from "@/components/ui/slider"
import { toast } from "@/components/ui/toast"
import { t } from "@/i18n"
import { formatDuration } from "@/lib/format"

/** Plays audio or video with the dashboard's own controls. */
export function MediaPlayer({
  kind,
  src,
}: {
  kind: "audio" | "video"
  src: string
}) {
  const ref = useRef<HTMLVideoElement>(null)
  const [playing, setPlaying] = useState(false)
  const [time, setTime] = useState(0)
  const [duration, setDuration] = useState(0)
  const Media = kind

  async function toggle() {
    const media = ref.current
    if (!media) return
    if (!media.paused) return media.pause()
    try {
      await media.play()
    } catch (error) {
      // Pausing before playback starts also rejects, and isn't a failure.
      if ((error as DOMException).name === "AbortError") return
      toast.add({ type: "error", title: t("This browser can't play the file") })
    }
  }

  return (
    <div className="flex w-72 max-w-full flex-col gap-2">
      <Media
        ref={ref}
        src={src}
        playsInline={kind === "video" || undefined}
        preload="metadata"
        className={kind === "video" ? "max-h-80 w-full rounded-lg" : undefined}
        onClick={toggle}
        onPlay={() => setPlaying(true)}
        onPause={() => setPlaying(false)}
        onTimeUpdate={(event) => setTime(event.currentTarget.currentTime)}
        onDurationChange={(event) => {
          // Some voice notes don't say how long they are.
          const total = event.currentTarget.duration
          setDuration(Number.isFinite(total) ? total : 0)
        }}
      />
      <div className="flex items-center gap-2">
        <Button
          type="button"
          size="icon-sm"
          aria-label={playing ? t("Pause") : t("Play")}
          onClick={toggle}
        >
          {playing ? <PauseIcon /> : <PlayIcon />}
        </Button>
        <Slider
          aria-label={t("Position")}
          value={[Math.min(time, duration)]}
          max={duration || 1}
          step={0.1}
          disabled={!duration}
          onValueChange={(next) => {
            const position = Array.isArray(next) ? next[0] : next
            setTime(position)
            if (ref.current) ref.current.currentTime = position
          }}
        />
        <span className="shrink-0 text-xs tabular-nums">
          {formatDuration(time)}
          {duration > 0 && ` / ${formatDuration(duration)}`}
        </span>
        {kind === "video" && (
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label={t("Full screen")}
            onClick={() => ref.current?.requestFullscreen()}
          >
            <MaximizeIcon />
          </Button>
        )}
      </div>
    </div>
  )
}
