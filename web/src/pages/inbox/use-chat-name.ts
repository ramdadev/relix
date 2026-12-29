import { formatPhone, isGroupJid } from "@/lib/format"
import { useMessages } from "@/lib/live"
import { useGroups } from "@/lib/queries"

/** Returns a function that names a chat from what this session knows about it. */
export function useChatName(deviceId: string) {
  const messages = useMessages(deviceId)
  const hasGroup = messages.some((message) => isGroupJid(message.chat))
  const groups = useGroups(deviceId, hasGroup)

  return (chat: string) => {
    if (chat === "status@broadcast") return "Status updates"
    if (isGroupJid(chat)) {
      return groups.data?.find((group) => group.JID === chat)?.Name ?? "Group"
    }
    const named = messages.findLast(
      (message) => message.chat === chat && message.senderName
    )
    return named?.senderName ?? formatPhone(chat)
  }
}
