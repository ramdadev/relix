import { t } from "@/i18n"
import { useChats } from "@/lib/chats"
import { formatPhone, isGroupJid } from "@/lib/format"
import { useGroups } from "@/lib/queries"

/** Returns a function that names a chat: your own name for it, the contact, the group, or the number. */
export function useChatName(deviceId: string) {
  const { data: chats = [] } = useChats(deviceId)
  const hasGroup = chats.some(({ chat }) => isGroupJid(chat))
  const groups = useGroups(deviceId, hasGroup)

  return (jid: string) => {
    const known = chats.find(({ chat }) => chat === jid)
    if (known?.custom_name) return known.custom_name
    if (isGroupJid(jid)) {
      return groups.data?.find((group) => group.JID === jid)?.Name ?? t("Group")
    }
    return known?.name || formatPhone(jid)
  }
}
