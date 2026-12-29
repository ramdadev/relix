import {
  DownloadIcon,
  FileTextIcon,
  ImageIcon,
  MicIcon,
  VideoIcon,
} from "lucide-react"
import { useEffect, useState } from "react"

import {
  Attachment,
  AttachmentAction,
  AttachmentActions,
  AttachmentContent,
  AttachmentDescription,
  AttachmentMedia,
  AttachmentTitle,
} from "@/components/ui/attachment"
import { MediaPlayer } from "@/components/media-player"
import type { ChatMessage } from "@/lib/live"
import { useAction, useDeviceApi } from "@/lib/queries"

const KINDS = {
  image: { label: "Photo", icon: ImageIcon },
  video: { label: "Video", icon: VideoIcon },
  audio: { label: "Audio", icon: MicIcon },
  document: { label: "Document", icon: FileTextIcon },
}

export function MediaAttachment({
  deviceId,
  message,
}: {
  deviceId: string
  message: ChatMessage
}) {
  const device = useDeviceApi(deviceId)
  const [url, setUrl] = useState<string>()
  const kind = message.mediaType!
  const { label, icon: Icon } = KINDS[kind]

  const load = useAction(() => device.downloadMedia(message.id), {
    onSuccess: (blob) => {
      const objectUrl = URL.createObjectURL(blob)
      if (kind !== "document") {
        setUrl(objectUrl)
        return
      }
      // Always saved, never opened: a received HTML file would run on this origin.
      const link = document.createElement("a")
      link.href = objectUrl
      link.download = message.text || message.id
      link.click()
      URL.revokeObjectURL(objectUrl)
    },
  })

  useEffect(() => {
    if (!url) return
    return () => URL.revokeObjectURL(url)
  }, [url])

  if (url && kind === "image") {
    return (
      <img
        src={url}
        alt={message.text || "Photo"}
        className="max-h-80 rounded-lg object-contain"
      />
    )
  }
  if (url && (kind === "video" || kind === "audio")) {
    return <MediaPlayer kind={kind} src={url} />
  }

  return (
    <Attachment size="sm" state={load.isPending ? "processing" : "done"}>
      <AttachmentMedia>
        <Icon />
      </AttachmentMedia>
      <AttachmentContent>
        <AttachmentTitle>{label}</AttachmentTitle>
        {message.mediaMime && (
          <AttachmentDescription>
            {message.mediaMime.split(";")[0]}
          </AttachmentDescription>
        )}
      </AttachmentContent>
      {!message.fromMe && (
        <AttachmentActions>
          <AttachmentAction
            aria-label={
              kind === "document"
                ? "Download file"
                : `Load ${label.toLowerCase()}`
            }
            disabled={load.isPending}
            onClick={() => load.mutate()}
          >
            <DownloadIcon />
          </AttachmentAction>
        </AttachmentActions>
      )}
    </Attachment>
  )
}
