import { useQuery } from "@tanstack/react-query"
import { XIcon } from "lucide-react"
import { useId } from "react"

import { ContactPicker } from "@/components/contact-picker"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { t } from "@/i18n"
import type { StatusAudience } from "@/lib/api"
import { useContacts } from "@/lib/contacts"
import { useDeviceId } from "@/lib/current-device"
import { formatPhone } from "@/lib/format"
import { keys, useDeviceApi } from "@/lib/queries"

const ITEMS: { value: StatusAudience["mode"]; label: string }[] = [
  { value: "all", label: t("As set on the phone") },
  { value: "only", label: t("Only some contacts") },
  { value: "except", label: t("Everyone except…") },
]

/** Chooses who gets a status. */
export function AudienceField({
  value: { mode, people },
  onChange,
}: {
  value: StatusAudience
  onChange: (audience: StatusAudience) => void
}) {
  const id = useId()
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const contacts = useContacts(deviceId)
  const privacy = useQuery({
    queryKey: keys.device(deviceId, "status-audience"),
    queryFn: device.statusAudience,
    retry: false,
  })
  const nameOf = (phone: string) =>
    contacts.data?.find((contact) => contact.phone === phone)?.name ??
    formatPhone(phone)

  return (
    <Field>
      <FieldLabel htmlFor={id}>{t("Who can see it")}</FieldLabel>
      <div className="flex flex-wrap items-center gap-2">
        <Select
          items={ITEMS}
          value={mode}
          onValueChange={(next) => next && onChange({ mode: next, people })}
          disabled={mode === "all" && privacy.data?.setting === "whitelist"}
        >
          <SelectTrigger id={id} className="w-56">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectGroup>
              {ITEMS.map((item) => (
                <SelectItem key={item.value} value={item.value}>
                  {item.label}
                </SelectItem>
              ))}
            </SelectGroup>
          </SelectContent>
        </Select>
        {mode !== "all" && (
          <ContactPicker
            savedOnly
            onPick={(phones) =>
              onChange({ mode, people: [...new Set([...people, ...phones])] })
            }
          />
        )}
      </div>
      {mode !== "all" && people.length > 0 && (
        <ul className="flex max-h-32 flex-wrap gap-1.5 overflow-y-auto">
          {people.map((phone) => (
            <li key={phone} className="max-w-full">
              <Badge variant="secondary" className="max-w-full pr-0.5">
                <span className="truncate">{nameOf(phone)}</span>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-xs"
                  className="size-4"
                  aria-label={t("Remove {name}", { name: nameOf(phone) })}
                  onClick={() =>
                    onChange({
                      mode,
                      people: people.filter((other) => other !== phone),
                    })
                  }
                >
                  <XIcon />
                </Button>
              </Badge>
            </li>
          ))}
        </ul>
      )}
      <FieldDescription>
        {mode !== "all" && people.length === 0
          ? t("Pick at least one contact.")
          : privacy.data
            ? privacy.data.setting === "whitelist"
              ? t(
                  "The phone shares statuses with {count} selected people only. Change that on the phone to use another choice here.",
                  { count: privacy.data.recipients }
                )
              : privacy.data.setting === "blacklist"
                ? t(
                    "The phone shares statuses with {count} contacts and leaves some out. Those never see it.",
                    { count: privacy.data.recipients }
                  )
                : t("The phone shares statuses with all {count} contacts.", {
                    count: privacy.data.recipients,
                  })
            : t("Never more people than the setting on the phone allows.")}
      </FieldDescription>
    </Field>
  )
}
