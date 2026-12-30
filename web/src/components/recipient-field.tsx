import { UsersIcon } from "lucide-react"
import { useId, useState } from "react"

import { QueryState } from "@/components/query-state"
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
import { useDeviceId } from "@/lib/current-device"
import { isGroupJid, recipientError } from "@/lib/format"
import { useGroups } from "@/lib/queries"

type RecipientFieldProps = {
  value: string
  onChange: (value: string) => void
  label?: string
  /** "group" only offers groups, "person" only phone numbers. */
  only?: "group" | "person"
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
  const group = groups.data?.find((item) => item.JID === value)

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
        {only !== "person" && (
          <InputGroupAddon align="inline-end">
            <InputGroupButton onClick={() => setPicking(true)}>
              <UsersIcon data-icon="inline-start" />
              {t("Groups")}
            </InputGroupButton>
          </InputGroupAddon>
        )}
      </InputGroup>
      {showError ? (
        <FieldError>{error}</FieldError>
      ) : (
        <FieldDescription>
          {group
            ? group.Name
            : only === "group"
              ? t("Pick one of the groups this number has joined.")
              : t("Phone number with country code.")}
        </FieldDescription>
      )}
      {only !== "person" && (
        <CommandDialog
          open={picking}
          onOpenChange={setPicking}
          title={t("Pick a group")}
          description={t("Search the groups this number has joined.")}
        >
          <Command>
            <CommandInput placeholder={t("Search groups…")} />
            <CommandList>
              <QueryState query={groups}>
                {(items) => (
                  <>
                    <CommandEmpty>{t("No groups found.")}</CommandEmpty>
                    <CommandGroup>
                      {items.map((item) => (
                        <CommandItem
                          key={item.JID}
                          value={`${item.Name} ${item.JID}`}
                          onSelect={() => {
                            onChange(item.JID)
                            setPicking(false)
                          }}
                        >
                          <UsersIcon />
                          <span className="truncate">{item.Name}</span>
                        </CommandItem>
                      ))}
                    </CommandGroup>
                  </>
                )}
              </QueryState>
            </CommandList>
          </Command>
        </CommandDialog>
      )}
    </Field>
  )
}
