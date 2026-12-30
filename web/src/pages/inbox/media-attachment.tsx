import {
  DownloadIcon,
  FileTextIcon,
  ImageIcon,
  MicIcon,
  StickerIcon,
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
import { t } from "@/i18n"
import { TYPE_LABEL } from "@/lib/message-preview"
import { useAction, useDeviceApi } from "@/lib/queries"
import type { ChatMessage } from "@/lib/types"
import { cn } from "@/lib/utils"

const ICONS = {
  image: ImageIcon,
  video: VideoIcon,
  audio: MicIcon,
  document: FileTextIcon,
  sticker: StickerIcon,
}

export type MediaKind = keyof typeof ICONS

export const isMedia = (type: ChatMessage["type"]): type is MediaKind =>
  type in ICONS

export function MediaAttachment({
  deviceId,
  message,
  kind,
}: {
  deviceId: string
  message: ChatMessage
  kind: MediaKind
}) {
  const device = useDeviceApi(deviceId)
  const [url, setUrl] = useState<string>()
  const label = TYPE_LABEL[kind]
  const Icon = ICONS[kind]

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

  if (url && (kind === "image" || kind === "sticker")) {
    return (
      <img
        src={url}
        alt={message.text || label}
        className={cn(
          "rounded-lg object-contain",
          kind === "sticker" ? "size-32" : "max-h-80"
        )}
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
        {message.media_mime && (
          <AttachmentDescription>
            {message.media_mime.split(";")[0]}
          </AttachmentDescription>
        )}
      </AttachmentContent>
      <AttachmentActions>
        <AttachmentAction
          aria-label={
            kind === "document"
              ? t("Download file")
              : t("Load {type}", { type: label.toLowerCase() })
          }
          disabled={load.isPending}
          onClick={() => load.mutate()}
        >
          <DownloadIcon />
        </AttachmentAction>
      </AttachmentActions>
    </Attachment>
  )
}
