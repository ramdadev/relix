import { useId, useState } from "react"

import { ChatLabel, LABEL_COLORS } from "@/components/chat-label"
import { SubmitButton } from "@/components/submit-button"
import { Button } from "@/components/ui/button"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { t } from "@/i18n"
import { api } from "@/lib/api"
import { keys, useAction } from "@/lib/queries"
import type { Label, LabelColor } from "@/lib/types"
import { cn } from "@/lib/utils"

const COLORS = Object.keys(LABEL_COLORS) as LabelColor[]

/** Creates a label, or changes the given one. */
export function LabelForm({
  label,
  onSaved,
  onCancel,
}: {
  label?: Label
  onSaved: (label: Label) => void
  onCancel: () => void
}) {
  const id = useId()
  const [name, setName] = useState(label?.name ?? "")
  const [color, setColor] = useState<LabelColor>(label?.color ?? "blue")
  const save = useAction(
    () => api.saveLabel({ id: label?.id, name: name.trim(), color }),
    { invalidate: [keys.labels], onSuccess: onSaved }
  )

  return (
    <form
      className="rounded-2xl border p-3"
      onSubmit={(event) => {
        event.preventDefault()
        save.mutate()
      }}
    >
      <FieldGroup className="gap-4">
        <Field>
          <FieldLabel htmlFor={`${id}-name`}>{t("Label name")}</FieldLabel>
          <Input
            id={`${id}-name`}
            value={name}
            maxLength={30}
            placeholder={t("New order")}
            autoFocus
            onChange={(event) => setName(event.target.value)}
          />
        </Field>
        <Field>
          <FieldLabel id={`${id}-color`}>{t("Color")}</FieldLabel>
          <ToggleGroup
            aria-labelledby={`${id}-color`}
            className="flex-wrap"
            value={[color]}
            onValueChange={([next]) => next && setColor(next as LabelColor)}
          >
            {COLORS.map((option) => (
              <ToggleGroupItem
                key={option}
                value={option}
                size="sm"
                aria-label={option}
                title={option}
                className="p-1 aria-pressed:bg-transparent aria-pressed:ring-2 aria-pressed:ring-primary"
              >
                <span
                  className={cn(
                    "flex size-full items-center justify-center rounded-2xl text-xs font-semibold",
                    LABEL_COLORS[option]
                  )}
                >
                  A
                </span>
              </ToggleGroupItem>
            ))}
          </ToggleGroup>
        </Field>
        <div className="flex flex-wrap items-center gap-2">
          <SubmitButton
            size="sm"
            pending={save.isPending}
            disabled={!name.trim()}
          >
            {label ? t("Save label") : t("Create label")}
          </SubmitButton>
          <Button type="button" variant="ghost" size="sm" onClick={onCancel}>
            {t("Cancel")}
          </Button>
          {name.trim() && (
            <ChatLabel
              label={{ name: name.trim(), color }}
              className="ml-auto"
            />
          )}
        </div>
      </FieldGroup>
    </form>
  )
}
