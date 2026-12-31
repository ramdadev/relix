import {
  AtSignIcon,
  BarChart3Icon,
  ContactIcon,
  FileTextIcon,
  ImageIcon,
  MapPinIcon,
  MessageSquareIcon,
  MicIcon,
  MousePointerClickIcon,
  StickerIcon,
  VideoIcon,
  type LucideIcon,
} from "lucide-react"
import { useId, useState } from "react"

import { MediaSourceField } from "@/components/media-source-field"
import { PhoneListField } from "@/components/phone-list-field"
import { RecipientField } from "@/components/recipient-field"
import { StringListField } from "@/components/string-list-field"
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Switch } from "@/components/ui/switch"
import { Textarea } from "@/components/ui/textarea"
import { VoiceRecorder } from "@/components/voice-recorder"
import { t } from "@/i18n"
import type { deviceApi, MediaSource } from "@/lib/api"
import {
  normalizeRecipient,
  parsePhoneList,
  recipientError,
} from "@/lib/format"
import { toSticker } from "@/lib/image"

type DeviceApi = ReturnType<typeof deviceApi>
export type SendFn = (api: DeviceApi, to: string) => Promise<unknown>

/** Each form renders its own fields and calls `submit` with how to send them. */
type FormProps = {
  submit: (send: SendFn) => void
  footer: (options?: { disabled?: boolean }) => React.ReactNode
}

export type MessageType = {
  value: string
  label: string
  icon: LucideIcon
  description: string
  Form: React.ComponentType<FormProps>
  groupOnly?: boolean
  /** Marked as such, because WhatsApp may not deliver it. */
  experimental?: boolean
}

export const MESSAGE_TYPES: MessageType[] = [
  {
    value: "text",
    label: t("Text"),
    icon: MessageSquareIcon,
    description: t("A plain text message."),
    Form: TextForm,
  },
  {
    value: "image",
    label: t("Image"),
    icon: ImageIcon,
    description: t("A photo with an optional caption."),
    Form: ImageForm,
  },
  {
    value: "video",
    label: t("Video"),
    icon: VideoIcon,
    description: t("A video with an optional caption."),
    Form: VideoForm,
  },
  {
    value: "audio",
    label: t("Audio"),
    icon: MicIcon,
    description: t("An audio file, or a voice note."),
    Form: AudioForm,
  },
  {
    value: "document",
    label: t("Document"),
    icon: FileTextIcon,
    description: t("Any file, sent as an attachment."),
    Form: DocumentForm,
  },
  {
    value: "sticker",
    label: t("Sticker"),
    icon: StickerIcon,
    description: t("An image shown without a bubble."),
    Form: StickerForm,
  },
  {
    value: "location",
    label: t("Location"),
    icon: MapPinIcon,
    description: t("A pin on the map."),
    Form: LocationForm,
  },
  {
    value: "contact",
    label: t("Contact"),
    icon: ContactIcon,
    description: t("A contact card people can save."),
    Form: ContactForm,
  },
  {
    value: "poll",
    label: t("Poll"),
    icon: BarChart3Icon,
    description: t("A question with up to 12 answers."),
    Form: PollForm,
  },
  {
    value: "mention",
    label: t("Mention"),
    icon: AtSignIcon,
    description: t("A group message that notifies the people you tag."),
    Form: MentionForm,
    groupOnly: true,
  },
  {
    value: "buttons",
    label: t("Buttons"),
    icon: MousePointerClickIcon,
    description: t(
      "WhatsApp often rejects these or hides the buttons. Use a poll or a numbered list if the message matters."
    ),
    Form: ButtonsForm,
    experimental: true,
  },
]

/** Recorded in the browser. The Send page has audio files instead. */
export const VOICE_MESSAGE: MessageType = {
  value: "voice",
  label: t("Voice message"),
  icon: MicIcon,
  description: t("Record one with your microphone."),
  Form: VoiceForm,
}

function Form({
  onSubmit,
  children,
}: {
  onSubmit: (field: (name: string) => string) => void
  children: React.ReactNode
}) {
  return (
    <form
      onSubmit={(event) => {
        event.preventDefault()
        const data = new FormData(event.currentTarget)
        onSubmit((name) => String(data.get(name) ?? "").trim())
      }}
    >
      <FieldGroup>{children}</FieldGroup>
    </form>
  )
}

function TextField({
  label,
  description,
  multiline,
  ...props
}: {
  label: string
  description?: string
  multiline?: boolean
} & Omit<React.ComponentProps<"input">, "ref">) {
  const id = useId()
  return (
    <Field>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      {multiline ? (
        <Textarea
          id={id}
          name={props.name}
          required={props.required}
          placeholder={props.placeholder}
          rows={4}
          className="max-h-80"
        />
      ) : (
        <Input id={id} {...props} />
      )}
      {description && <FieldDescription>{description}</FieldDescription>}
    </Field>
  )
}

function TextForm({ submit, footer }: FormProps) {
  return (
    <Form
      onSubmit={(field) => {
        const message = field("message")
        submit(async (api, phone) => {
          await api.sendText({ phone, message })
        })
      }}
    >
      <TextField label={t("Message")} name="message" multiline required />
      {footer()}
    </Form>
  )
}

function CaptionedMediaForm({
  kind,
  accept,
  submit,
  footer,
}: FormProps & { kind: "image" | "video"; accept: string }) {
  const [source, setSource] = useState<MediaSource>()
  return (
    <Form
      onSubmit={(field) => {
        if (!source) return
        const caption = field("caption")
        submit(async (api, phone) => {
          await api.sendMedia(kind, phone, source, { caption })
        })
      }}
    >
      <MediaSourceField accept={accept} onChange={setSource} />
      <TextField label={t("Caption (optional)")} name="caption" />
      {footer({ disabled: !source })}
    </Form>
  )
}

function ImageForm(props: FormProps) {
  return <CaptionedMediaForm kind="image" accept="image/*" {...props} />
}

function VideoForm(props: FormProps) {
  return <CaptionedMediaForm kind="video" accept="video/*" {...props} />
}

function AudioForm({ submit, footer }: FormProps) {
  const id = useId()
  const [source, setSource] = useState<MediaSource>()
  const [ptt, setPtt] = useState(false)
  return (
    <Form
      onSubmit={() => {
        if (!source) return
        submit(async (api, phone) => {
          await api.sendMedia("audio", phone, source, { ptt })
        })
      }}
    >
      <MediaSourceField accept="audio/*" onChange={setSource} />
      <Field orientation="horizontal">
        <FieldContent>
          <FieldLabel htmlFor={id}>{t("Send as a voice note")}</FieldLabel>
          <FieldDescription>
            {t("Use an OGG file with Opus audio. Other formats may not play.")}
          </FieldDescription>
        </FieldContent>
        <Switch id={id} checked={ptt} onCheckedChange={setPtt} />
      </Field>
      {footer({ disabled: !source })}
    </Form>
  )
}

function DocumentForm({ submit, footer }: FormProps) {
  const [source, setSource] = useState<MediaSource>()
  return (
    <Form
      onSubmit={(field) => {
        if (!source) return
        const caption = field("caption")
        const filename = field("filename")
        submit(async (api, phone) => {
          await api.sendMedia("document", phone, source, {
            caption,
            filename,
          })
        })
      }}
    >
      <MediaSourceField onChange={setSource} />
      <TextField
        label={t("File name (optional)")}
        name="filename"
        placeholder={source?.file?.name ?? "report.pdf"}
        description={t(
          "What the recipient sees. Defaults to the original name."
        )}
      />
      <TextField label={t("Caption (optional)")} name="caption" />
      {footer({ disabled: !source })}
    </Form>
  )
}

function StickerForm({ submit, footer }: FormProps) {
  const [source, setSource] = useState<MediaSource>()
  return (
    <Form
      onSubmit={() => {
        if (!source) return
        submit(async (api, phone) => {
          const sticker = source.file
            ? { file: await toSticker(source.file) }
            : source
          await api.sendMedia("sticker", phone, sticker)
        })
      }}
    >
      <MediaSourceField
        accept="image/*"
        hint={t(
          "Uploads are converted to WebP. Links must already point to a WebP file."
        )}
        onChange={setSource}
      />
      {footer({ disabled: !source })}
    </Form>
  )
}

function LocationForm({ submit, footer }: FormProps) {
  return (
    <Form
      onSubmit={(field) => {
        const name = field("name")
        const body = {
          latitude: Number(field("latitude")),
          longitude: Number(field("longitude")),
          name,
          address: field("address"),
        }
        submit(async (api, phone) => {
          await api.sendLocation({ phone, ...body })
        })
      }}
    >
      <div className="grid gap-6 sm:grid-cols-2">
        <TextField
          label={t("Latitude")}
          name="latitude"
          type="number"
          step="any"
          min={-90}
          max={90}
          placeholder="-6.2088"
          required
        />
        <TextField
          label={t("Longitude")}
          name="longitude"
          type="number"
          step="any"
          min={-180}
          max={180}
          placeholder="106.8456"
          required
        />
      </div>
      <TextField label={t("Name (optional)")} name="name" />
      <TextField label={t("Address (optional)")} name="address" />
      {footer()}
    </Form>
  )
}

function ContactForm({ submit, footer }: FormProps) {
  const [phone, setPhone] = useState("")
  return (
    <Form
      onSubmit={(field) => {
        const contact_name = field("name")
        const contact_phone = normalizeRecipient(phone)
        submit(async (api, to) => {
          await api.sendContact({
            phone: to,
            contact_name,
            contact_phone,
          })
        })
      }}
    >
      <TextField label={t("Contact name")} name="name" required />
      <RecipientField
        label={t("Contact phone")}
        only="person"
        value={phone}
        onChange={setPhone}
      />
      {footer({ disabled: !!recipientError(phone) })}
    </Form>
  )
}

function PollForm({ submit, footer }: FormProps) {
  const id = useId()
  const [options, setOptions] = useState(["", ""])
  const [multiple, setMultiple] = useState(false)
  const trimmed = options.map((option) => option.trim())
  const duplicate = new Set(trimmed).size !== trimmed.length

  return (
    <Form
      onSubmit={(field) => {
        const question = field("question")
        submit(async (api, phone) => {
          await api.sendPoll({
            phone,
            question,
            options: trimmed,
            selectable_count: multiple ? 0 : 1,
          })
        })
      }}
    >
      <TextField label={t("Question")} name="question" required />
      <StringListField
        legend={t("Answers")}
        itemLabel={t("Answer")}
        values={options}
        onChange={setOptions}
        min={2}
        max={12}
      />
      <Field orientation="horizontal">
        <FieldLabel htmlFor={id}>{t("Allow more than one answer")}</FieldLabel>
        <Switch id={id} checked={multiple} onCheckedChange={setMultiple} />
      </Field>
      {footer({ disabled: duplicate })}
    </Form>
  )
}

function MentionForm({ submit, footer }: FormProps) {
  const [people, setPeople] = useState("")
  const { valid, invalid } = parsePhoneList(people)
  return (
    <Form
      onSubmit={(field) => {
        // WhatsApp only highlights a mention when its @number is in the text.
        const text = field("message")
        const missing = valid.filter((phone) => !text.includes(`@${phone}`))
        const message = [text, ...missing.map((phone) => `@${phone}`)].join(" ")
        submit(async (api, group_jid) => {
          await api.sendMention({ group_jid, message, mentions: valid })
        })
      }}
    >
      <PhoneListField
        label={t("People to mention")}
        value={people}
        onChange={setPeople}
      />
      <TextField
        label={t("Message")}
        name="message"
        description={t(
          "Type @number where the name should appear. Anyone you leave out is added at the end."
        )}
        multiline
        required
      />
      {footer({ disabled: valid.length === 0 || invalid.length > 0 })}
    </Form>
  )
}

function ButtonsForm({ submit, footer }: FormProps) {
  const [labels, setLabels] = useState([""])
  return (
    <Form
      onSubmit={(field) => {
        const body = field("body")
        const buttons = labels.map((text, index) => ({
          id: `btn${index + 1}`,
          text: text.trim(),
        }))
        submit(async (api, phone) => {
          await api.sendButtons({
            phone,
            body,
            footer: field("footer"),
            buttons,
          })
        })
      }}
    >
      <TextField label={t("Message")} name="body" multiline required />
      <TextField label={t("Footer (optional)")} name="footer" />
      <StringListField
        legend={t("Buttons")}
        itemLabel={t("Button")}
        values={labels}
        onChange={setLabels}
        min={1}
        max={3}
      />
      {footer()}
    </Form>
  )
}

function VoiceForm({ submit, footer }: FormProps) {
  const [file, setFile] = useState<File>()
  return (
    <Form
      onSubmit={() => {
        if (!file) return
        submit(async (api, phone) => {
          await api.sendMedia("audio", phone, { file }, { ptt: true })
        })
      }}
    >
      <VoiceRecorder onChange={setFile} />
      {footer({ disabled: !file })}
    </Form>
  )
}
