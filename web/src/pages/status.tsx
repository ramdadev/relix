import { useId, useState } from "react"

import { ColorField } from "@/components/color-field"
import { Page } from "@/components/page"
import { SubmitButton } from "@/components/submit-button"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import { t } from "@/i18n"
import { useDeviceId } from "@/lib/current-device"
import { isHexColor } from "@/lib/format"
import { useAction, useDeviceApi } from "@/lib/queries"

const DEFAULT_BACKGROUND = "0e7490"

const toArgb = (hex: string) => 0xff000000 + parseInt(hex, 16)

export default function StatusPage() {
  return (
    <Page
      title={t("Status")}
      description={t("Post an update your contacts can see for 24 hours.")}
    >
      <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>{t("Text")}</CardTitle>
            <CardDescription>
              {t("Words on a colored background.")}
            </CardDescription>
          </CardHeader>
          <CardContent>
            <TextStatusForm />
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle>{t("Photo")}</CardTitle>
            <CardDescription>
              {t("A picture with an optional caption.")}
            </CardDescription>
          </CardHeader>
          <CardContent>
            <ImageStatusForm />
          </CardContent>
        </Card>
      </div>
    </Page>
  )
}

function TextStatusForm() {
  const id = useId()
  const device = useDeviceApi(useDeviceId())
  const [text, setText] = useState("")
  const [background, setBackground] = useState(DEFAULT_BACKGROUND)
  const post = useAction(
    () => device.sendTextStatus(text.trim(), toArgb(background)),
    { success: t("Status posted"), onSuccess: () => setText("") }
  )

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault()
        post.mutate()
      }}
    >
      <FieldGroup>
        <Field>
          <FieldLabel htmlFor={`${id}-text`}>{t("Text")}</FieldLabel>
          <Textarea
            id={`${id}-text`}
            className="max-h-60"
            value={text}
            onChange={(event) => setText(event.target.value)}
            required
          />
        </Field>
        <ColorField
          label={t("Background")}
          value={background}
          onChange={setBackground}
        />
        <SubmitButton
          className="self-start"
          pending={post.isPending}
          disabled={!text.trim() || !isHexColor(background)}
        >
          {t("Post status")}
        </SubmitButton>
      </FieldGroup>
    </form>
  )
}

function ImageStatusForm() {
  const id = useId()
  const device = useDeviceApi(useDeviceId())
  const [url, setUrl] = useState("")
  const [caption, setCaption] = useState("")
  const post = useAction(
    () => device.sendImageStatus(url.trim(), caption.trim()),
    {
      success: t("Status posted"),
      onSuccess: () => {
        setUrl("")
        setCaption("")
      },
    }
  )

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault()
        post.mutate()
      }}
    >
      <FieldGroup>
        <Field>
          <FieldLabel htmlFor={`${id}-url`}>{t("Photo link")}</FieldLabel>
          <Input
            id={`${id}-url`}
            type="url"
            placeholder="https://example.com/photo.jpg"
            value={url}
            onChange={(event) => setUrl(event.target.value)}
            required
          />
          <FieldDescription>
            {t("The server downloads it, so the link must be public.")}
          </FieldDescription>
        </Field>
        <Field>
          <FieldLabel htmlFor={`${id}-caption`}>
            {t("Caption (optional)")}
          </FieldLabel>
          <Input
            id={`${id}-caption`}
            value={caption}
            onChange={(event) => setCaption(event.target.value)}
          />
        </Field>
        <SubmitButton
          className="self-start"
          pending={post.isPending}
          disabled={!url.trim()}
        >
          {t("Post status")}
        </SubmitButton>
      </FieldGroup>
    </form>
  )
}
