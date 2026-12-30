import { MicIcon, RotateCcwIcon, SquareIcon } from "lucide-react"
import { useEffect, useRef, useState } from "react"

import { MediaPlayer } from "@/components/media-player"
import { Button } from "@/components/ui/button"
import {
  Field,
  FieldDescription,
  FieldError,
  FieldTitle,
} from "@/components/ui/field"
import { Spinner } from "@/components/ui/spinner"
import { t } from "@/i18n"
import { formatDuration } from "@/lib/format"
import { toVoice } from "@/lib/voice"

const MAX_SECONDS = 5 * 60

type State =
  | { step: "idle"; error?: string }
  | { step: "busy" }
  | { step: "recording" }
  | { step: "done"; url: string }

function microphoneError(error: unknown) {
  switch (error instanceof DOMException && error.name) {
    case "NotAllowedError":
      return t(
        "The browser blocks the microphone. Allow it for this site and try again."
      )
    case "NotFoundError":
      return t("No microphone found.")
    default:
      return t("Couldn't use the microphone. Another app may be using it.")
  }
}

/** Records from the microphone, and gives a voice message to listen to before it is sent. */
export function VoiceRecorder({
  onChange,
}: {
  onChange: (file: File | undefined) => void
}) {
  const [state, setState] = useState<State>({ step: "idle" })
  const [seconds, setSeconds] = useState(0)
  const recorder = useRef<MediaRecorder>(undefined)
  const mounted = useRef(false)

  useEffect(() => {
    mounted.current = true
    return () => {
      mounted.current = false
      // Leaving the page or the tab turns the microphone off.
      recorder.current?.stream.getTracks().forEach((track) => track.stop())
    }
  }, [])

  const url = state.step === "done" ? state.url : undefined
  useEffect(() => {
    if (url) return () => URL.revokeObjectURL(url)
  }, [url])

  const isRecording = state.step === "recording"
  useEffect(() => {
    if (!isRecording) return
    const start = performance.now()
    const timer = setInterval(() => {
      const elapsed = (performance.now() - start) / 1000
      setSeconds(elapsed)
      if (elapsed >= MAX_SECONDS) stop()
    }, 200)
    return () => clearInterval(timer)
  }, [isRecording])

  function stop() {
    if (recorder.current?.state === "recording") recorder.current.stop()
  }

  async function start() {
    onChange(undefined)
    setSeconds(0)
    setState({ step: "busy" })
    let stream: MediaStream | undefined
    try {
      stream = await navigator.mediaDevices.getUserMedia({ audio: true })
      if (!mounted.current) {
        stream.getTracks().forEach((track) => track.stop())
        return
      }
      const next = new MediaRecorder(stream)
      const chunks: Blob[] = []
      next.ondataavailable = ({ data }) => chunks.push(data)
      next.onstop = () => {
        next.stream.getTracks().forEach((track) => track.stop())
        if (mounted.current) void finish(new File(chunks, "recording"))
      }
      recorder.current = next
      next.start()
      setState({ step: "recording" })
    } catch (error) {
      stream?.getTracks().forEach((track) => track.stop())
      if (mounted.current) {
        setState({ step: "idle", error: microphoneError(error) })
      }
    }
  }

  async function finish(recording: File) {
    setState({ step: "busy" })
    try {
      const voice = await toVoice(recording)
      if (!mounted.current) return
      setState({ step: "done", url: URL.createObjectURL(voice) })
      onChange(voice)
    } catch (error) {
      if (mounted.current) {
        setState({ step: "idle", error: (error as Error).message })
      }
    }
  }

  // Browsers only offer the microphone and the audio encoder to secure pages.
  const canRecord =
    !!navigator.mediaDevices &&
    "MediaRecorder" in window &&
    "AudioEncoder" in window
  const error = state.step === "idle" ? state.error : undefined

  return (
    <Field data-invalid={!!error || undefined}>
      <FieldTitle>{t("Recording")}</FieldTitle>
      <div className="flex min-h-14 flex-wrap items-center gap-3 rounded-md border border-dashed p-3">
        {state.step === "done" ? (
          <>
            <MediaPlayer kind="audio" src={state.url} />
            <Button type="button" variant="outline" size="sm" onClick={start}>
              <RotateCcwIcon data-icon="inline-start" />
              {t("Record again")}
            </Button>
          </>
        ) : isRecording ? (
          <>
            <Button type="button" variant="destructive" onClick={stop}>
              <SquareIcon data-icon="inline-start" />
              {t("Stop")}
            </Button>
            <span
              role="timer"
              className="flex items-center gap-2 text-sm tabular-nums"
            >
              <span className="size-2 rounded-full bg-destructive motion-safe:animate-pulse" />
              {formatDuration(seconds)} / {formatDuration(MAX_SECONDS)}
            </span>
          </>
        ) : (
          <Button
            type="button"
            variant="outline"
            disabled={!canRecord || state.step === "busy"}
            onClick={start}
          >
            {state.step === "busy" ? (
              <Spinner data-icon="inline-start" />
            ) : (
              <MicIcon data-icon="inline-start" />
            )}
            {t("Start recording")}
          </Button>
        )}
      </div>
      {error && <FieldError>{error}</FieldError>}
      <FieldDescription>
        {canRecord
          ? t("Listen to it before you post. Nothing is sent until then.")
          : t(
              "This browser can't record here. Open Relix over HTTPS or on localhost, in a recent browser."
            )}
      </FieldDescription>
    </Field>
  )
}
