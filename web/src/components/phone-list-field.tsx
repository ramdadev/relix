import { useId } from "react"

import { ContactPicker } from "@/components/contact-picker"
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@/components/ui/field"
import { Textarea } from "@/components/ui/textarea"
import { t } from "@/i18n"
import { parsePhoneList } from "@/lib/format"

export function PhoneListField({
  label,
  value,
  onChange,
  required = true,
  contacts = true,
}: {
  label: string
  value: string
  onChange: (value: string) => void
  required?: boolean
  /** Offers to pick numbers from the contacts. */
  contacts?: boolean
}) {
  const id = useId()
  const { valid, invalid } = parsePhoneList(value)

  return (
    <Field data-invalid={invalid.length > 0 || undefined}>
      <div className="flex items-center justify-between gap-2">
        <FieldLabel htmlFor={id}>{label}</FieldLabel>
        {contacts && (
          <ContactPicker
            onPick={(phones) =>
              onChange(
                [...new Set([...valid, ...invalid, ...phones])].join("\n")
              )
            }
          />
        )}
      </div>
      <Textarea
        id={id}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder={"628123456789\n628987654321"}
        rows={4}
        className="max-h-60 font-mono"
        aria-invalid={invalid.length > 0 || undefined}
        required={required}
      />
      {invalid.length > 0 ? (
        <FieldError>
          {t("Check these numbers: {numbers}", { numbers: invalid.join(", ") })}
        </FieldError>
      ) : (
        <FieldDescription>
          {valid.length > 0
            ? t("{count} numbers", { count: valid.length })
            : t("One per line, with country code.")}
        </FieldDescription>
      )}
    </Field>
  )
}
