import { t } from "@/i18n"
import { useChats } from "@/lib/chats"
import { useContacts } from "@/lib/contacts"
import { formatPhone, isGroupJid, jidUser } from "@/lib/format"
import { useGroups } from "@/lib/queries"

/** Returns a function that names a chat: your own name for it, the contact, the group, or the number. */
export function useChatName(deviceId: string) {
  const { data: chats = [] } = useChats(deviceId)
  const { data: contacts } = useContacts(deviceId)
  const hasGroup = chats.some(({ chat }) => isGroupJid(chat))
  const groups = useGroups(deviceId, hasGroup)

  const nameOf = (jid: string) => {
    const known = chats.find(({ chat }) => chat === jid)
    if (known?.custom_name) return known.custom_name
    if (isGroupJid(jid)) {
      return groups.data?.find((group) => group.JID === jid)?.Name ?? t("Group")
    }
    // Someone you haven't chatted with yet is only among the contacts.
    const name =
      known?.name || contacts?.find((contact) => contact.jid === jid)?.name
    // WhatsApp writes some names as the number with spaces and dashes.
    const isNumber = name?.replace(/[\s()+-]/g, "") === jidUser(jid)
    return name && !isNumber ? name : formatPhone(jid)
  }
  return (jid: string) =>
    !isGroupJid(jid) && jidUser(jid) === deviceId
      ? `${nameOf(jid)} ${t("(you)")}`
      : nameOf(jid)
}
