import { useChats } from "@/lib/chats"
import { formatPhone, isGroupJid } from "@/lib/format"
import { useGroups } from "@/lib/queries"

/** Returns a function that names a chat: the contact, the group, or the number. */
export function useChatName(deviceId: string) {
  const { data: chats = [] } = useChats(deviceId)
  const hasGroup = chats.some(({ chat }) => isGroupJid(chat))
  const groups = useGroups(deviceId, hasGroup)

  return (jid: string) => {
    if (isGroupJid(jid)) {
      return groups.data?.find((group) => group.JID === jid)?.Name ?? "Group"
    }
    return chats.find(({ chat }) => chat === jid)?.name || formatPhone(jid)
  }
}
