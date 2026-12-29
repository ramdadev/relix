import { useId, useState } from "react"

import { SubmitButton } from "@/components/submit-button"
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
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
    success: next ? "Label saved" : "Label removed",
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
          <FieldLabel htmlFor={id}>Label</FieldLabel>
          <Input
            id={id}
            value={label}
            maxLength={MAX_LABEL_LENGTH}
            placeholder="Online store"
            onChange={(event) => setLabel(event.target.value)}
          />
          <FieldDescription>
            Shown instead of{" "}
            {device.phone ? formatPhone(device.phone) : "the number"}. Only
            people using this dashboard see it.
          </FieldDescription>
        </Field>
        <SubmitButton
          className="self-start"
          pending={save.isPending}
          disabled={next === current}
        >
          Save label
        </SubmitButton>
      </FieldGroup>
    </form>
  )
}
