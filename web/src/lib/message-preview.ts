import { t } from "@/i18n"
import type { ChatMessage } from "@/lib/types"

export const TYPE_LABEL = {
  text: t("Message"),
  image: t("Photo"),
  video: t("Video"),
  audio: t("Audio"),
  document: t("Document"),
  sticker: t("Sticker"),
  location: t("Location"),
  contact: t("Contact"),
  poll: t("Poll"),
}

export function messagePreview(message: ChatMessage) {
  if (message.revoked) return t("Deleted message")
  return message.text || TYPE_LABEL[message.type]
}
