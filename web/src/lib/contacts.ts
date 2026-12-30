import { useQuery } from "@tanstack/react-query"

import { deviceApi } from "@/lib/api"
import { formatPhone } from "@/lib/format"
import { keys, queryClient } from "@/lib/queries"
import type { Contact } from "@/lib/types"

const contactsKey = (deviceId: string) => keys.device(deviceId, "contacts")

/** The phone's address book, and the people named or labelled in Relix. */
export const useContacts = (deviceId: string, enabled = true) =>
  useQuery({
    queryKey: contactsKey(deviceId),
    queryFn: deviceApi(deviceId).contacts,
    enabled,
  })

export const refreshContacts = (deviceId: string) =>
  queryClient.invalidateQueries({ queryKey: contactsKey(deviceId) })

export const contactName = (contact: Contact) =>
  contact.name || formatPhone(contact.phone)

/** Finds contacts by name, or by number however it is written. */
export function searchContacts(
  contacts: Contact[],
  search: string,
  labelId?: string
) {
  const term = search.trim().toLowerCase()
  const digits = /^[\d\s()+.-]+$/.test(term) ? term.replace(/\D/g, "") : ""
  return contacts.filter(
    ({ name = "", phone, labels }) =>
      (name.toLowerCase().includes(term) ||
        (digits !== "" && phone.includes(digits))) &&
      (!labelId || labels.some(({ id }) => id === labelId))
  )
}
