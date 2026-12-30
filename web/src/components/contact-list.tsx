import {
  ContactIcon,
  MessageSquareIcon,
  PencilIcon,
  Trash2Icon,
  UserPlusIcon,
} from "lucide-react"
import { useId, useState } from "react"
import { Link } from "react-router"

import { ChatDialog } from "@/components/chat-dialog"
import { ChatLabels } from "@/components/chat-label"
import { ConfirmDialog } from "@/components/confirm-dialog"
import { ContactAvatar } from "@/components/contact-avatar"
import { LabelFilter } from "@/components/label-filter"
import { EmptyState, QueryState } from "@/components/query-state"
import { RecipientField } from "@/components/recipient-field"
import { SearchField } from "@/components/search-field"
import { SubmitButton } from "@/components/submit-button"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import {
  Item,
  ItemActions,
  ItemContent,
  ItemDescription,
  ItemMedia,
  ItemTitle,
} from "@/components/ui/item"
import { t } from "@/i18n"
import { refreshChats } from "@/lib/chats"
import {
  contactName,
  refreshContacts,
  searchContacts,
  useContacts,
} from "@/lib/contacts"
import { devicePath } from "@/lib/current-device"
import {
  formatPhone,
  jidUser,
  normalizeRecipient,
  recipientError,
  toJid,
} from "@/lib/format"
import { useAction, useDeviceApi, useLabels } from "@/lib/queries"
import type { Contact } from "@/lib/types"

const PAGE = 60

export function ContactList({ deviceId }: { deviceId: string }) {
  const contacts = useContacts(deviceId)
  const { data: labels = [] } = useLabels()
  const [search, setSearch] = useState("")
  const [chosenLabel, setChosenLabel] = useState<string>()
  // The label may have been deleted since.
  const labelId = labels.find(({ id }) => id === chosenLabel)?.id
  const [shown, setShown] = useState(PAGE)

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Your contacts")}</CardTitle>
        <CardDescription>
          {t("From the phone's address book, and the ones you add here.")}
        </CardDescription>
        <CardAction>
          <AddContact deviceId={deviceId} />
        </CardAction>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        <div className="flex flex-col gap-3 md:flex-row md:items-center">
          <SearchField
            className="md:max-w-sm"
            label={t("Search contacts")}
            value={search}
            onChange={(value) => {
              setSearch(value)
              setShown(PAGE)
            }}
          />
          <LabelFilter
            title={t("Show only contacts with a label")}
            labels={labels}
            value={labelId}
            onChange={(id) => {
              setChosenLabel(id)
              setShown(PAGE)
            }}
          />
        </div>
        <QueryState query={contacts} rows={4}>
          {(all) => {
            const found = searchContacts(all, search, labelId)
            if (found.length === 0) {
              return (
                <EmptyState
                  icon={ContactIcon}
                  title={
                    all.length === 0 ? t("No contacts yet") : t("No matches")
                  }
                  description={
                    all.length === 0
                      ? t(
                          "Contacts appear after the phone has synced. You can also add one yourself."
                        )
                      : t("Try another name, number or label.")
                  }
                />
              )
            }
            return (
              <>
                <ul className="grid grid-cols-1 gap-2 lg:grid-cols-2 2xl:grid-cols-3">
                  {found.slice(0, shown).map((contact) => (
                    <li key={contact.phone} className="min-w-0">
                      <ContactRow deviceId={deviceId} contact={contact} />
                    </li>
                  ))}
                </ul>
                <div className="flex flex-wrap items-center gap-3 text-sm text-muted-foreground">
                  {t("{count} contacts", { count: found.length })}
                  {found.length > shown && (
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => setShown(shown + PAGE)}
                    >
                      {t("Show more")}
                    </Button>
                  )}
                </div>
              </>
            )
          }}
        </QueryState>
      </CardContent>
    </Card>
  )
}

function ContactRow({
  deviceId,
  contact,
}: {
  deviceId: string
  contact: Contact
}) {
  const device = useDeviceApi(deviceId)
  const name = contactName(contact)
  const remove = useAction(
    () => device.updateChat(contact.jid, { name: "", labels: [] }),
    {
      success: t("Contact removed"),
      onSuccess: () => {
        refreshChats(deviceId)
        refreshContacts(deviceId)
      },
    }
  )

  return (
    <Item variant="outline" size="sm" className="h-full flex-nowrap">
      <ItemMedia>
        <ContactAvatar jid={contact.jid} name={name} />
      </ItemMedia>
      <ItemContent className="min-w-0">
        <ItemTitle className="max-w-full">
          <span className="truncate">{name}</span>
        </ItemTitle>
        {contact.name && (
          <ItemDescription className="tabular-nums">
            {formatPhone(contact.phone)}
          </ItemDescription>
        )}
        <span className="flex flex-wrap gap-1">
          {!contact.saved && (
            <Badge variant="outline">{t("Only in Relix")}</Badge>
          )}
          <ChatLabels labels={contact.labels} />
        </span>
      </ItemContent>
      <ItemActions className="gap-1">
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={t("Send a message to {name}", { name })}
          title={t("Send message")}
          render={
            <Link
              to={devicePath(
                deviceId,
                `inbox/${encodeURIComponent(contact.jid)}`
              )}
            />
          }
          nativeButton={false}
        >
          <MessageSquareIcon />
        </Button>
        <ChatDialog
          deviceId={deviceId}
          chat={{ ...contact, chat: contact.jid }}
          icon={PencilIcon}
        />
        {!contact.saved && (
          <ConfirmDialog
            trigger={
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={t("Remove {name}", { name })}
                title={t("Remove contact")}
              >
                <Trash2Icon />
              </Button>
            }
            title={t("Remove {name}?", { name })}
            description={t(
              "This deletes the name and labels from Relix. Messages are kept."
            )}
            action={t("Remove contact")}
            onConfirm={() => remove.mutateAsync()}
          />
        )}
      </ItemActions>
    </Item>
  )
}

function AddContact({ deviceId }: { deviceId: string }) {
  const [open, setOpen] = useState(false)
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={<Button size="sm" />}>
        <UserPlusIcon data-icon="inline-start" />
        {t("Add contact")}
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("Add contact")}</DialogTitle>
          <DialogDescription>
            {t("Saved in Relix only, not on the phone. The name is encrypted.")}
          </DialogDescription>
        </DialogHeader>
        <AddContactForm deviceId={deviceId} onDone={() => setOpen(false)} />
      </DialogContent>
    </Dialog>
  )
}

function AddContactForm({
  deviceId,
  onDone,
}: {
  deviceId: string
  onDone: () => void
}) {
  const id = useId()
  const device = useDeviceApi(deviceId)
  const { data: contacts = [] } = useContacts(deviceId)
  const [name, setName] = useState("")
  const [phone, setPhone] = useState("")
  const jid = toJid(normalizeRecipient(phone))
  const known = contacts.find((contact) => contact.jid === jid)
  const valid = !recipientError(phone) && /^\d+@s\.whatsapp\.net$/.test(jid)

  const save = useAction(() => device.updateChat(jid, { name: name.trim() }), {
    success: t("Contact saved"),
    onSuccess: () => {
      refreshChats(deviceId)
      refreshContacts(deviceId)
      onDone()
    },
  })

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault()
        save.mutate()
      }}
    >
      <FieldGroup>
        <Field>
          <FieldLabel htmlFor={id}>{t("Name")}</FieldLabel>
          <Input
            id={id}
            value={name}
            maxLength={100}
            autoComplete="off"
            required
            onChange={(event) => setName(event.target.value)}
          />
        </Field>
        <RecipientField
          label={t("Phone number")}
          only="number"
          value={phone}
          onChange={setPhone}
        />
        {known && (
          <p className="text-sm text-muted-foreground">
            {t("{number} is already in your contacts and gets this name.", {
              number: formatPhone(jidUser(jid)),
            })}
          </p>
        )}
        <SubmitButton
          pending={save.isPending}
          disabled={!valid || !name.trim()}
        >
          {t("Save contact")}
        </SubmitButton>
      </FieldGroup>
    </form>
  )
}
