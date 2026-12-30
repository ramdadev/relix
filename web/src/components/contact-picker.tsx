import { ContactIcon } from "lucide-react"
import { useId, useState } from "react"

import { ChatLabels } from "@/components/chat-label"
import { ContactAvatar } from "@/components/contact-avatar"
import { LabelFilter } from "@/components/label-filter"
import { EmptyState, QueryState } from "@/components/query-state"
import { SearchField } from "@/components/search-field"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { Label } from "@/components/ui/label"
import { t } from "@/i18n"
import { contactName, searchContacts, useContacts } from "@/lib/contacts"
import { useDeviceId } from "@/lib/current-device"
import { formatPhone } from "@/lib/format"
import { useLabels } from "@/lib/queries"

const MAX_SHOWN = 200

/** A button that opens the contacts to pick several of them. */
export function ContactPicker({
  onPick,
  savedOnly = false,
}: {
  onPick: (phones: string[]) => void
  /** Leaves out people who are only in Relix. */
  savedOnly?: boolean
}) {
  const [open, setOpen] = useState(false)
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger
        render={<Button type="button" variant="outline" size="xs" />}
      >
        <ContactIcon data-icon="inline-start" />
        {t("Pick contacts")}
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("Pick contacts")}</DialogTitle>
          <DialogDescription>
            {t("Their numbers are added to the list.")}
          </DialogDescription>
        </DialogHeader>
        <Picker
          savedOnly={savedOnly}
          onPick={(phones) => {
            onPick(phones)
            setOpen(false)
          }}
        />
      </DialogContent>
    </Dialog>
  )
}

function Picker({
  onPick,
  savedOnly,
}: {
  onPick: (phones: string[]) => void
  savedOnly: boolean
}) {
  const id = useId()
  const contacts = useContacts(useDeviceId())
  const { data: labels = [] } = useLabels()
  const [search, setSearch] = useState("")
  const [chosenLabel, setChosenLabel] = useState<string>()
  // The label may have been deleted since.
  const labelId = labels.find(({ id }) => id === chosenLabel)?.id
  const [picked, setPicked] = useState<ReadonlySet<string>>(new Set())

  const toggle = (phones: string[], on: boolean) =>
    setPicked((current) => {
      const next = new Set(current)
      for (const phone of phones) {
        if (on) next.add(phone)
        else next.delete(phone)
      }
      return next
    })

  return (
    <>
      <div className="flex min-w-0 flex-col gap-3">
        <SearchField
          label={t("Search contacts")}
          value={search}
          onChange={setSearch}
        />
        <LabelFilter
          title={t("Show only contacts with a label")}
          labels={labels}
          value={labelId}
          onChange={setChosenLabel}
        />
        <QueryState query={contacts} rows={5}>
          {(known) => {
            const all = savedOnly ? known.filter(({ saved }) => saved) : known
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
                      ? t("Add someone on the Contacts page.")
                      : t("Try another name, number or label.")
                  }
                />
              )
            }
            const phones = found.map(({ phone }) => phone)
            const count = phones.filter((phone) => picked.has(phone)).length
            return (
              <>
                <div className="flex items-center gap-3 px-2">
                  <Checkbox
                    id={`${id}-all`}
                    checked={count === phones.length}
                    indeterminate={count > 0 && count < phones.length}
                    onCheckedChange={(on) => toggle(phones, on)}
                  />
                  <Label htmlFor={`${id}-all`}>
                    {t("Select all ({count})", { count: phones.length })}
                  </Label>
                </div>
                <ul className="-mx-1 max-h-[40vh] overflow-y-auto px-1">
                  {found.slice(0, MAX_SHOWN).map((contact) => (
                    <li key={contact.phone}>
                      <Label
                        htmlFor={`${id}-${contact.phone}`}
                        className="flex items-center gap-3 rounded-sm px-2 py-1.5 font-normal hover:bg-muted"
                      >
                        <Checkbox
                          id={`${id}-${contact.phone}`}
                          checked={picked.has(contact.phone)}
                          onCheckedChange={(on) => toggle([contact.phone], on)}
                        />
                        <ContactAvatar
                          size="sm"
                          jid={contact.jid}
                          name={contactName(contact)}
                        />
                        <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                          <span className="truncate leading-5">
                            {contactName(contact)}
                          </span>
                          {contact.name && (
                            <span className="text-xs text-muted-foreground tabular-nums">
                              {formatPhone(contact.phone)}
                            </span>
                          )}
                        </span>
                        <span className="max-w-2/5">
                          <ChatLabels labels={contact.labels} />
                        </span>
                      </Label>
                    </li>
                  ))}
                </ul>
                {found.length > MAX_SHOWN && (
                  <p className="px-2 text-sm text-muted-foreground">
                    {t("Only the first {count} are shown. Search for others.", {
                      count: MAX_SHOWN,
                    })}
                  </p>
                )}
              </>
            )
          }}
        </QueryState>
      </div>
      <DialogFooter>
        <Button
          type="button"
          disabled={picked.size === 0}
          onClick={() => onPick([...picked])}
        >
          {picked.size === 0
            ? t("Add")
            : t("Add {count} contacts", { count: picked.size })}
        </Button>
      </DialogFooter>
    </>
  )
}
