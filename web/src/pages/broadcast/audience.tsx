import { CircleAlertIcon } from "lucide-react"
import { useId, useState } from "react"

import { FileField } from "@/components/file-field"
import { PhoneListField } from "@/components/phone-list-field"
import { Alert, AlertDescription } from "@/components/ui/alert"
import {
  Field,
  FieldDescription,
  FieldGroup,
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { t } from "@/i18n"
import {
  findPhoneColumn,
  listAudience,
  readSheet,
  sheetAudience,
  type Audience,
  type Sheet,
} from "@/lib/broadcasts"

/** What was entered so far. Both ways are kept when switching between them. */
export type AudienceInput = {
  from: "list" | "sheet"
  list: string
  sheet?: Sheet
  phoneColumn: number
  countryCode: string
}

export const NO_AUDIENCE: AudienceInput = {
  from: "list",
  list: "",
  phoneColumn: 0,
  countryCode: "",
}

export function toAudience(input: AudienceInput): Audience {
  if (input.from === "list") return listAudience(input.list)
  if (!input.sheet) return { people: [], invalid: [], local: 0, repeated: 0 }
  return sheetAudience(input.sheet, input.phoneColumn, input.countryCode)
}

/** Chooses who gets the broadcast: typed or picked numbers, or a CSV file. */
export function AudiencePicker({
  value,
  audience,
  onChange,
}: {
  value: AudienceInput
  audience: Audience
  onChange: (value: AudienceInput) => void
}) {
  const id = useId()
  const [file, setFile] = useState<File>()
  const { sheet } = value

  async function pick(next: File | undefined) {
    setFile(next)
    const read = next && readSheet(next.name, await next.text())
    onChange({
      ...value,
      sheet: read,
      phoneColumn: read ? Math.max(findPhoneColumn(read), 0) : 0,
    })
  }

  const columns = (sheet?.columns ?? []).map((label, index) => ({
    value: index,
    label,
  }))

  return (
    <Tabs
      value={value.from}
      onValueChange={(from) => onChange({ ...value, from })}
      className="gap-4"
    >
      <TabsList>
        <TabsTrigger value="list">{t("Numbers")}</TabsTrigger>
        <TabsTrigger value="sheet">{t("CSV file")}</TabsTrigger>
      </TabsList>
      <TabsContent value="list">
        <PhoneListField
          label={t("Recipients")}
          value={value.list}
          onChange={(list) => onChange({ ...value, list })}
        />
      </TabsContent>
      <TabsContent value="sheet">
        <FieldGroup>
          <Field>
            <FieldTitle>{t("File")}</FieldTitle>
            <FileField file={file} accept=".csv,text/csv" onChange={pick} />
            <FieldDescription>
              {t(
                "In Excel or Google Sheets, save the list as CSV. The first row holds the names of the columns, which become tags for the message."
              )}
            </FieldDescription>
          </Field>
          {sheet && columns.length > 0 && (
            <>
              <div className="grid gap-5 sm:grid-cols-2">
                <Field>
                  <FieldLabel htmlFor={`${id}-column`}>
                    {t("Column with the phone numbers")}
                  </FieldLabel>
                  <Select
                    items={columns}
                    value={value.phoneColumn}
                    onValueChange={(phoneColumn) =>
                      phoneColumn !== null &&
                      onChange({ ...value, phoneColumn })
                    }
                  >
                    <SelectTrigger id={`${id}-column`}>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectGroup>
                        {columns.map((column) => (
                          <SelectItem key={column.value} value={column.value}>
                            {column.label}
                          </SelectItem>
                        ))}
                      </SelectGroup>
                    </SelectContent>
                  </Select>
                </Field>
                {audience.local > 0 && (
                  <Field>
                    <FieldLabel htmlFor={`${id}-code`}>
                      {t("Country code instead of the 0")}
                    </FieldLabel>
                    <Input
                      id={`${id}-code`}
                      inputMode="numeric"
                      placeholder="62"
                      value={value.countryCode}
                      onChange={(event) =>
                        onChange({ ...value, countryCode: event.target.value })
                      }
                    />
                    <FieldDescription>
                      {t("{count} numbers start with 0.", {
                        count: audience.local,
                      })}
                    </FieldDescription>
                  </Field>
                )}
              </div>
              <p className="text-sm text-muted-foreground">
                {t("{count} people get a message.", {
                  count: audience.people.length,
                })}
              </p>
              {audience.invalid.length > 0 && (
                <Alert>
                  <CircleAlertIcon />
                  <AlertDescription>
                    {t(
                      "{count} rows are left out, because this isn't a phone number with country code: {examples}",
                      {
                        count: audience.invalid.length,
                        examples:
                          audience.invalid.slice(0, 5).join(", ") +
                          (audience.invalid.length > 5 ? ", …" : ""),
                      }
                    )}
                  </AlertDescription>
                </Alert>
              )}
              {audience.repeated > 0 && (
                <Alert>
                  <CircleAlertIcon />
                  <AlertDescription>
                    {t(
                      "{count} rows repeat a number, so some people get more than one message.",
                      { count: audience.repeated }
                    )}
                  </AlertDescription>
                </Alert>
              )}
            </>
          )}
        </FieldGroup>
      </TabsContent>
    </Tabs>
  )
}
