import { useId, useState } from "react"

import { FileField } from "@/components/file-field"
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
  FieldTitle,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { t } from "@/i18n"
import type { MediaSource } from "@/lib/api"

const MAX_BYTES = 50 * 1024 * 1024

export function MediaSourceField({
  accept,
  hint,
  onChange,
}: {
  accept?: string
  hint?: string
  onChange: (source: MediaSource | undefined) => void
}) {
  const id = useId()
  const [file, setFile] = useState<File>()
  const tooLarge = !!file && file.size > MAX_BYTES

  return (
    <Tabs
      defaultValue="file"
      onValueChange={() => {
        setFile(undefined)
        onChange(undefined)
      }}
    >
      <TabsList>
        <TabsTrigger value="file">{t("Upload")}</TabsTrigger>
        <TabsTrigger value="url">{t("From a link")}</TabsTrigger>
      </TabsList>
      <TabsContent value="file">
        <Field data-invalid={tooLarge || undefined}>
          <FieldTitle>{t("File")}</FieldTitle>
          <FileField
            file={file}
            accept={accept}
            invalid={tooLarge}
            onChange={(next) => {
              const isTooLarge = !!next && next.size > MAX_BYTES
              setFile(next)
              onChange(next && !isTooLarge ? { file: next } : undefined)
            }}
          />
          {tooLarge ? (
            <FieldError>{t("That file is over the 50 MB limit.")}</FieldError>
          ) : (
            <FieldDescription>{hint ?? t("Up to 50 MB.")}</FieldDescription>
          )}
        </Field>
      </TabsContent>
      <TabsContent value="url">
        <Field>
          <FieldLabel htmlFor={`${id}-url`}>{t("Link")}</FieldLabel>
          <Input
            id={`${id}-url`}
            type="url"
            placeholder="https://example.com/file"
            required
            onChange={(event) => {
              const url = event.target.value.trim()
              onChange(url ? { url } : undefined)
            }}
          />
          <FieldDescription>
            {t("The server downloads it, so the link must be public.")}
          </FieldDescription>
        </Field>
      </TabsContent>
    </Tabs>
  )
}
