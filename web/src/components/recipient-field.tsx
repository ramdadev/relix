import { ContactIcon, UsersIcon } from "lucide-react"
import { useId, useState } from "react"

import { ContactAvatar } from "@/components/contact-avatar"
import {
  Command,
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command"
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@/components/ui/field"
import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupInput,
} from "@/components/ui/input-group"
import { t } from "@/i18n"
import { contactName, searchContacts, useContacts } from "@/lib/contacts"
import { useDeviceId } from "@/lib/current-device"
import {
  formatPhone,
  isGroupJid,
  normalizeRecipient,
  recipientError,
  toJid,
} from "@/lib/format"
import { useGroups } from "@/lib/queries"

const MAX_SHOWN = 50

type RecipientFieldProps = {
  value: string
  onChange: (value: string) => void
  label?: string
  /** "group" only offers groups, "person" only contacts, "number" nothing. */
  only?: "group" | "person" | "number"
}

export function RecipientField({
  value,
  onChange,
  label = t("To"),
  only,
}: RecipientFieldProps) {
  const id = useId()
  const deviceId = useDeviceId()
  const [picking, setPicking] = useState(false)
  const [touched, setTouched] = useState(false)
  const groups = useGroups(deviceId, picking || isGroupJid(value))
  const contacts = useContacts(deviceId, only !== "group" && only !== "number")
  const jid = toJid(normalizeRecipient(value))
  const chosen =
    groups.data?.find((item) => item.JID === value)?.Name ??
    contacts.data?.find((contact) => contact.jid === jid)?.name

  const error =
    recipientError(value) ??
    (only === "group" && !isGroupJid(value) ? t("Pick a group.") : undefined)
  const showError = touched && !!error

  return (
    <Field data-invalid={showError || undefined}>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <InputGroup>
        <InputGroupInput
          id={id}
          value={value}
          onChange={(event) => onChange(event.target.value)}
          onBlur={() => setTouched(true)}
          placeholder={only === "group" ? "1203630…@g.us" : "628123456789"}
          autoComplete="off"
          aria-invalid={showError || undefined}
          required
        />
        {only !== "number" && (
          <InputGroupAddon align="inline-end">
            <InputGroupButton onClick={() => setPicking(true)}>
              {only === "group" ? (
                <UsersIcon data-icon="inline-start" />
              ) : (
                <ContactIcon data-icon="inline-start" />
              )}
              {only === "group" ? t("Groups") : t("Contacts")}
            </InputGroupButton>
          </InputGroupAddon>
        )}
      </InputGroup>
      {showError ? (
        <FieldError>{error}</FieldError>
      ) : (
        <FieldDescription>
          {chosen
            ? chosen
            : only === "group"
              ? t("Pick one of the groups this number has joined.")
              : t("Phone number with country code.")}
        </FieldDescription>
      )}
      {only !== "number" && (
        <CommandDialog
          open={picking}
          onOpenChange={setPicking}
          title={only === "group" ? t("Pick a group") : t("Pick a contact")}
          description={
            only === "group"
              ? t("Search the groups this number has joined.")
              : t("Search by name or number.")
          }
        >
          <RecipientOptions
            deviceId={deviceId}
            only={only}
            onPick={(recipient) => {
              onChange(recipient)
              setPicking(false)
            }}
          />
        </CommandDialog>
      )}
    </Field>
  )
}

function RecipientOptions({
  deviceId,
  only,
  onPick,
}: {
  deviceId: string
  only?: "group" | "person"
  onPick: (recipient: string) => void
}) {
  const [search, setSearch] = useState("")
  const contacts = useContacts(deviceId, only !== "group")
  const groups = useGroups(deviceId, only !== "person")
  const term = search.trim().toLowerCase()
  // Filtered here, because the command list is slow with thousands of items.
  const people = searchContacts(contacts.data ?? [], search)
  const rooms = (groups.data ?? []).filter(({ Name }) =>
    Name.toLowerCase().includes(term)
  )
  const error = contacts.error ?? groups.error

  return (
    <Command shouldFilter={false}>
      <CommandInput
        placeholder={
          only === "group"
            ? t("Search groups…")
            : only === "person"
              ? t("Search contacts")
              : t("Search contacts and groups")
        }
        value={search}
        onValueChange={setSearch}
      />
      <CommandList>
        <CommandEmpty>
          {contacts.isLoading || groups.isLoading
            ? t("Loading…")
            : (error?.message ?? t("No matches"))}
        </CommandEmpty>
        {people.length > 0 && (
          <CommandGroup heading={t("Contacts")}>
            {people.slice(0, MAX_SHOWN).map((contact) => (
              <CommandItem
                key={contact.jid}
                value={contact.jid}
                onSelect={() => onPick(contact.phone)}
              >
                <ContactAvatar
                  size="sm"
                  jid={contact.jid}
                  name={contactName(contact)}
                />
                <span className="flex-1 truncate">{contactName(contact)}</span>
                {contact.name && (
                  <span className="shrink-0 text-xs text-muted-foreground tabular-nums">
                    {formatPhone(contact.phone)}
                  </span>
                )}
              </CommandItem>
            ))}
          </CommandGroup>
        )}
        {rooms.length > 0 && (
          <CommandGroup heading={t("Groups")}>
            {rooms.slice(0, MAX_SHOWN).map((room) => (
              <CommandItem
                key={room.JID}
                value={room.JID}
                onSelect={() => onPick(room.JID)}
              >
                <UsersIcon />
                <span className="truncate">{room.Name}</span>
              </CommandItem>
            ))}
          </CommandGroup>
        )}
      </CommandList>
    </Command>
  )
}
