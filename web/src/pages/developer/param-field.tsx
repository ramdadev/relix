import { useId } from "react"

import { FileField } from "@/components/file-field"
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldLabel,
  FieldTitle,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Switch } from "@/components/ui/switch"
import { t } from "@/i18n"
import type { FormValue } from "@/lib/code-samples"
import type { FormFieldSpec, Parameter } from "@/lib/openapi"

function Name({ name, required }: { name: string; required?: boolean }) {
  return (
    <>
      <span className="font-mono">{name}</span>
      {required && (
        <span className="text-xs font-normal text-muted-foreground">
          {t("required")}
        </span>
      )}
    </>
  )
}

/** A path or query value, with the control that fits its type. */
export function ParamField({
  parameter,
  value,
  onChange,
}: {
  parameter: Parameter
  value: string
  onChange: (value: string) => void
}) {
  const id = useId()
  const { name, required, description, example, schema } = parameter

  if (schema?.type === "boolean") {
    return (
      <Field orientation="horizontal">
        <FieldContent>
          <FieldLabel htmlFor={id}>
            <Name name={name} required={required} />
          </FieldLabel>
          {description && <FieldDescription>{description}</FieldDescription>}
        </FieldContent>
        <Switch
          id={id}
          checked={value === "true"}
          onCheckedChange={(checked) => onChange(checked ? "true" : "")}
        />
      </Field>
    )
  }
  return (
    <Field>
      <FieldLabel htmlFor={id}>
        <Name name={name} required={required} />
      </FieldLabel>
      <Input
        id={id}
        className="font-mono"
        autoComplete="off"
        spellCheck={false}
        value={value}
        placeholder={example === undefined ? undefined : String(example)}
        onChange={(event) => onChange(event.target.value)}
      />
      {description && <FieldDescription>{description}</FieldDescription>}
    </Field>
  )
}

/** One part of a file upload form. */
export function UploadField({
  field,
  value,
  onChange,
}: {
  field: FormFieldSpec
  value: FormValue | undefined
  onChange: (value: FormValue | undefined) => void
}) {
  const id = useId()
  const { name, description, format, enum: options } = field

  if (format === "binary") {
    return (
      <Field>
        <FieldTitle>
          <Name name={name} />
        </FieldTitle>
        <FileField
          file={value instanceof File ? value : undefined}
          onChange={onChange}
        />
      </Field>
    )
  }
  const text = typeof value === "string" ? value : ""
  return (
    <Field>
      <FieldLabel htmlFor={id}>
        <Name name={name} />
      </FieldLabel>
      {options ? (
        <Select
          items={options.map((option) => ({ value: option, label: option }))}
          value={text || null}
          onValueChange={(next) => onChange(next ?? undefined)}
        >
          <SelectTrigger id={id} className="font-mono">
            <SelectValue placeholder={t("Not set")} />
          </SelectTrigger>
          <SelectContent>
            <SelectGroup>
              {options.map((option) => (
                <SelectItem key={option} value={option}>
                  {option}
                </SelectItem>
              ))}
            </SelectGroup>
          </SelectContent>
        </Select>
      ) : (
        <Input
          id={id}
          className="font-mono"
          autoComplete="off"
          value={text}
          onChange={(event) => onChange(event.target.value)}
        />
      )}
      {description && <FieldDescription>{description}</FieldDescription>}
    </Field>
  )
}
