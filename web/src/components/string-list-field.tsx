import { PlusIcon, XIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { Field, FieldLegend, FieldSet } from "@/components/ui/field"
import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupInput,
} from "@/components/ui/input-group"
import { t } from "@/i18n"

export function StringListField({
  legend,
  itemLabel,
  values,
  onChange,
  min,
  max,
}: {
  legend: string
  itemLabel: string
  values: string[]
  onChange: (values: string[]) => void
  min: number
  max: number
}) {
  return (
    <FieldSet className="gap-3">
      <FieldLegend variant="label" className="mb-0">
        {legend}
      </FieldLegend>
      {values.map((value, index) => (
        <Field key={index}>
          <InputGroup>
            <InputGroupInput
              value={value}
              aria-label={`${itemLabel} ${index + 1}`}
              placeholder={`${itemLabel} ${index + 1}`}
              required
              onChange={(event) =>
                onChange(values.with(index, event.target.value))
              }
            />
            {values.length > min && (
              <InputGroupAddon align="inline-end">
                <InputGroupButton
                  size="icon-xs"
                  aria-label={t("Remove {item} {number}", {
                    item: itemLabel.toLowerCase(),
                    number: index + 1,
                  })}
                  onClick={() => onChange(values.toSpliced(index, 1))}
                >
                  <XIcon />
                </InputGroupButton>
              </InputGroupAddon>
            )}
          </InputGroup>
        </Field>
      ))}
      {values.length < max && (
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="self-start"
          onClick={() => onChange([...values, ""])}
        >
          <PlusIcon data-icon="inline-start" />
          {t("Add {item}", { item: itemLabel.toLowerCase() })}
        </Button>
      )}
    </FieldSet>
  )
}
