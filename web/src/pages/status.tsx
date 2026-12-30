import { useId, useState } from "react"

import { AudienceField } from "@/components/audience-field"
import { ColorField } from "@/components/color-field"
import { MediaSourceField } from "@/components/media-source-field"
import { Page } from "@/components/page"
import { StatusList } from "@/components/status-list"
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
  FieldError,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { Textarea } from "@/components/ui/textarea"
import { t } from "@/i18n"
import type { MediaSource, StatusAudience, StatusKind } from "@/lib/api"
import { useDeviceId } from "@/lib/current-device"
import { isHexColor } from "@/lib/format"
import { useAction, useDeviceApi } from "@/lib/queries"
import { refreshStatuses } from "@/lib/statuses"
import { toVoice } from "@/lib/voice"

const DEFAULT_BACKGROUND = "0e7490"

const FILES: Record<
  StatusKind,
  { label: string; accept: string; megabytes: number; hint: string }
> = {
  image: {
    label: t("Photo"),
    accept: "image/*",
    megabytes: 16,
    hint: t("Up to 16 MB."),
  },
  video: {
    label: t("Video"),
    accept: "video/mp4",
    megabytes: 50,
    hint: t("An MP4 file up to 50 MB. Keep it short."),
  },
  audio: {
    label: t("Voice"),
    accept: "audio/*",
    megabytes: 16,
    hint: t(
      "Any audio file up to 16 MB. A link has to lead to an OGG file with Opus audio."
    ),
  },
}
const KINDS = Object.keys(FILES) as StatusKind[]

const toArgb = (hex: string) => 0xff000000 + parseInt(hex, 16)

export default function StatusPage() {
  const deviceId = useDeviceId()
  const [audience, setAudience] = useState<StatusAudience>({
    mode: "all",
    people: [],
  })
  const form = { audience, onAudienceChange: setAudience }

  return (
    <Page
      title={t("Status")}
      description={t("Post an update your contacts can see for 24 hours.")}
    >
      <StatusList deviceId={deviceId} />
      <Card>
        <CardHeader>
          <CardTitle>{t("New status")}</CardTitle>
          <CardDescription>
            {t("Text, a photo, a video or your voice.")}
          </CardDescription>
        </CardHeader>
        <CardContent>
          <Tabs defaultValue="text" className="gap-6">
            <TabsList>
              <TabsTrigger value="text">{t("Text")}</TabsTrigger>
              {KINDS.map((kind) => (
                <TabsTrigger key={kind} value={kind}>
                  {FILES[kind].label}
                </TabsTrigger>
              ))}
            </TabsList>
            <TabsContent value="text">
              <TextStatusForm {...form} />
            </TabsContent>
            {KINDS.map((kind) => (
              <TabsContent key={kind} value={kind}>
                <FileStatusForm kind={kind} {...form} />
              </TabsContent>
            ))}
          </Tabs>
        </CardContent>
      </Card>
    </Page>
  )
}

type FormProps = {
  audience: StatusAudience
  onAudienceChange: (audience: StatusAudience) => void
}

const isComplete = ({ mode, people }: StatusAudience) =>
  mode === "all" || people.length > 0

function TextStatusForm({ audience, onAudienceChange }: FormProps) {
  const id = useId()
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const [text, setText] = useState("")
  const [background, setBackground] = useState(DEFAULT_BACKGROUND)
  const post = useAction(
    () => device.sendTextStatus(text.trim(), toArgb(background), audience),
    {
      success: t("Status posted"),
      onSuccess: () => {
        refreshStatuses(deviceId)
        setText("")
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
        <AudienceField value={audience} onChange={onAudienceChange} />
        <SubmitButton
          className="self-start"
          pending={post.isPending}
          disabled={
            !text.trim() || !isHexColor(background) || !isComplete(audience)
          }
        >
          {t("Post status")}
        </SubmitButton>
      </FieldGroup>
    </form>
  )
}

function FileStatusForm({ kind, ...props }: FormProps & { kind: StatusKind }) {
  const [round, setRound] = useState(0)
  // A new round empties the form, including the chosen file.
  return (
    <FileFields
      key={round}
      kind={kind}
      onPosted={() => setRound(round + 1)}
      {...props}
    />
  )
}

function FileFields({
  kind,
  onPosted,
  audience,
  onAudienceChange,
}: FormProps & { kind: StatusKind; onPosted: () => void }) {
  const id = useId()
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const [source, setSource] = useState<MediaSource>()
  const [caption, setCaption] = useState("")
  const [background, setBackground] = useState(DEFAULT_BACKGROUND)
  const { accept, hint, megabytes } = FILES[kind]
  const isVoice = kind === "audio"
  const tooLarge = !!source?.file && source.file.size > megabytes * 1024 * 1024
  const post = useAction(
    async ({ file, url }: MediaSource) =>
      device.sendFileStatus(
        kind,
        { url, file: file && isVoice ? await toVoice(file) : file },
        isVoice
          ? { background_color: toArgb(background) }
          : { caption: caption.trim() },
        audience
      ),
    {
      success: t("Status posted"),
      onSuccess: () => {
        refreshStatuses(deviceId)
        onPosted()
      },
    }
  )

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault()
        if (source) post.mutate(source)
      }}
    >
      <FieldGroup>
        <MediaSourceField
          accept={accept}
          hint={hint}
          canRecord={isVoice}
          onChange={setSource}
        />
        {tooLarge && (
          <FieldError>
            {t("That file is over the {size} MB limit.", { size: megabytes })}
          </FieldError>
        )}
        {isVoice ? (
          <ColorField
            label={t("Background")}
            value={background}
            onChange={setBackground}
          />
        ) : (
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
        )}
        <AudienceField value={audience} onChange={onAudienceChange} />
        <SubmitButton
          className="self-start"
          pending={post.isPending}
          disabled={
            !source ||
            tooLarge ||
            !isComplete(audience) ||
            (isVoice && !isHexColor(background))
          }
        >
          {t("Post status")}
        </SubmitButton>
      </FieldGroup>
    </form>
  )
}
