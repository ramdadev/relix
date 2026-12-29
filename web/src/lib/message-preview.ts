import type { ChatMessage } from "@/lib/live"

const MEDIA_LABEL = {
  image: "Photo",
  audio: "Audio",
  video: "Video",
  document: "Document",
}

export function messagePreview(message: ChatMessage) {
  if (message.revoked) return "Deleted message"
  return (
    message.text || (message.mediaType ? MEDIA_LABEL[message.mediaType] : "")
  )
}
