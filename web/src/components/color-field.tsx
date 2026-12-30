import { CheckIcon } from "lucide-react"
import { useId } from "react"

import { Field, FieldLabel } from "@/components/ui/field"
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
  InputGroupText,
} from "@/components/ui/input-group"
import { isHexColor } from "@/lib/format"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { t } from "@/i18n"

// Dark enough for the white text WhatsApp puts on top.
const COLORS = [
  { name: t("Teal"), hex: "0e7490" },
  { name: t("Green"), hex: "15803d" },
  { name: t("Blue"), hex: "1d4ed8" },
  { name: t("Violet"), hex: "6d28d9" },
  { name: t("Pink"), hex: "be185d" },
  { name: t("Orange"), hex: "c2410c" },
  { name: t("Gray"), hex: "334155" },
  { name: t("Black"), hex: "111827" },
]

/** `value` is six hex digits without the leading #. */
export function ColorField({
  label,
  value,
  onChange,
}: {
  label: string
  value: string
  onChange: (value: string) => void
}) {
  const id = useId()
  return (
    <Field>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <ToggleGroup
        aria-label={t("{name} presets", { name: label })}
        className="flex-wrap"
        value={[value.toLowerCase()]}
        onValueChange={([next]) => next && onChange(next)}
      >
        {COLORS.map(({ name, hex }) => (
          <ToggleGroupItem
            key={hex}
            value={hex}
            aria-label={name}
            className="group/color size-8 min-w-8 border border-input p-0 text-white hover:text-white"
            style={{ backgroundColor: `#${hex}` }}
          >
            <CheckIcon className="opacity-0 group-aria-pressed/color:opacity-100" />
          </ToggleGroupItem>
        ))}
      </ToggleGroup>
      <InputGroup className="max-w-36">
        <InputGroupAddon>
          <InputGroupText>#</InputGroupText>
        </InputGroupAddon>
        <InputGroupInput
          id={id}
          value={value}
          spellCheck={false}
          autoComplete="off"
          aria-invalid={!isHexColor(value) || undefined}
          onChange={(event) =>
            onChange(event.target.value.replace(/[^\da-f]/gi, "").slice(0, 6))
          }
        />
        <InputGroupAddon align="inline-end">
          <span
            className="size-4 rounded-sm border"
            style={{
              backgroundColor: isHexColor(value) ? `#${value}` : undefined,
            }}
          />
        </InputGroupAddon>
      </InputGroup>
    </Field>
  )
}
