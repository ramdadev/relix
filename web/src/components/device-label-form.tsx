import { useId, useState } from "react"

import { SubmitButton } from "@/components/submit-button"
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { t } from "@/i18n"
import { formatPhone } from "@/lib/format"
import { keys, useAction, useDeviceApi } from "@/lib/queries"
import type { Device } from "@/lib/types"

export const MAX_LABEL_LENGTH = 50

export function DeviceLabelForm({
  device,
  onDone,
}: {
  device: Device
  onDone?: () => void
}) {
  const id = useId()
  const api = useDeviceApi(device.id)
  const current = device.label ?? ""
  const [label, setLabel] = useState(current)
  const next = label.trim()

  const save = useAction(() => api.setLabel(next), {
    success: next ? t("Label saved") : t("Label removed"),
    invalidate: [keys.devices],
    onSuccess: onDone,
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
          <FieldLabel htmlFor={id}>{t("Label")}</FieldLabel>
          <Input
            id={id}
            value={label}
            maxLength={MAX_LABEL_LENGTH}
            placeholder={t("Online store")}
            onChange={(event) => setLabel(event.target.value)}
          />
          <FieldDescription>
            {t(
              "Shown instead of {number}. Only people using this dashboard see it.",
              {
                number: device.phone
                  ? formatPhone(device.phone)
                  : t("the number"),
              }
            )}
          </FieldDescription>
        </Field>
        <SubmitButton
          className="self-start"
          pending={save.isPending}
          disabled={next === current}
        >
          {t("Save label")}
        </SubmitButton>
      </FieldGroup>
    </form>
  )
}
