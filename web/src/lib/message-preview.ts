import type { ChatMessage } from "@/lib/types"

export const TYPE_LABEL = {
  text: "Message",
  image: "Photo",
  video: "Video",
  audio: "Audio",
  document: "Document",
  sticker: "Sticker",
  location: "Location",
  contact: "Contact",
  poll: "Poll",
}

export function messagePreview(message: ChatMessage) {
  if (message.revoked) return "Deleted message"
  return message.text || TYPE_LABEL[message.type]
}
