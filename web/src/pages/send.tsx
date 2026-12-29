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
  SendIcon,
  StickerIcon,
  VideoIcon,
  type LucideIcon,
} from "lucide-react"
import { useId, useState } from "react"
import { useSearchParams } from "react-router"

import { MediaSourceField } from "@/components/media-source-field"
import { Page } from "@/components/page"
import { PhoneListField } from "@/components/phone-list-field"
import { RecipientField } from "@/components/recipient-field"
import { StringListField } from "@/components/string-list-field"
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
  FieldContent,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Switch } from "@/components/ui/switch"
import { Textarea } from "@/components/ui/textarea"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import type { deviceApi, MediaSource } from "@/lib/api"
import { useDeviceId } from "@/lib/current-device"
import {
  isGroupJid,
  normalizeRecipient,
  parsePhoneList,
  recipientError,
  toJid,
} from "@/lib/format"
import { toSticker } from "@/lib/image"
import { addSentMessage, type ChatMessage } from "@/lib/live"
import { useAction, useDeviceApi } from "@/lib/queries"

type DeviceApi = ReturnType<typeof deviceApi>
type Sent = {
  id?: string
  content: Pick<ChatMessage, "text" | "mediaType">
}
type SendFn = (api: DeviceApi, to: string) => Promise<Sent>

/** Each form renders its own fields and calls `submit` with how to send them. */
type FormProps = {
  submit: (send: SendFn) => void
  footer: (options?: { disabled?: boolean }) => React.ReactNode
}

type MessageType = {
  value: string
  label: string
  icon: LucideIcon
  description: string
  Form: React.ComponentType<FormProps>
  groupOnly?: boolean
}

const TYPES: MessageType[] = [
  {
    value: "text",
    label: "Text",
    icon: MessageSquareIcon,
    description: "A plain text message.",
    Form: TextForm,
  },
  {
    value: "image",
    label: "Image",
    icon: ImageIcon,
    description: "A photo with an optional caption.",
    Form: ImageForm,
  },
  {
    value: "video",
    label: "Video",
    icon: VideoIcon,
    description: "A video with an optional caption.",
    Form: VideoForm,
  },
  {
    value: "audio",
    label: "Audio",
    icon: MicIcon,
    description: "An audio file, or a voice note.",
    Form: AudioForm,
  },
  {
    value: "document",
    label: "Document",
    icon: FileTextIcon,
    description: "Any file, sent as an attachment.",
    Form: DocumentForm,
  },
  {
    value: "sticker",
    label: "Sticker",
    icon: StickerIcon,
    description: "An image shown without a bubble.",
    Form: StickerForm,
  },
  {
    value: "location",
    label: "Location",
    icon: MapPinIcon,
    description: "A pin on the map.",
    Form: LocationForm,
  },
  {
    value: "contact",
    label: "Contact",
    icon: ContactIcon,
    description: "A contact card people can save.",
    Form: ContactForm,
  },
  {
    value: "poll",
    label: "Poll",
    icon: BarChart3Icon,
    description: "A question with up to 12 answers.",
    Form: PollForm,
  },
  {
    value: "mention",
    label: "Mention",
    icon: AtSignIcon,
    description: "A group message that notifies the people you tag.",
    Form: MentionForm,
    groupOnly: true,
  },
  {
    value: "buttons",
    label: "Buttons",
    icon: MousePointerClickIcon,
    description:
      "Experimental. WhatsApp often rejects these or hides the buttons.",
    Form: ButtonsForm,
  },
]

export default function SendPage() {
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const [params, setParams] = useSearchParams()
  const [to, setTo] = useState(params.get("to") ?? "")
  const [formKey, setFormKey] = useState(0)

  const type =
    TYPES.find((item) => item.value === params.get("type")) ?? TYPES[0]
  const recipient = normalizeRecipient(to)
  const invalid =
    !!recipientError(to) || (type.groupOnly && !isGroupJid(recipient))

  const send = useAction((run: SendFn) => run(device, recipient), {
    success: "Message sent",
    onSuccess: ({ id, content }) => {
      addSentMessage(deviceId, toJid(recipient), id, content)
      setFormKey((key) => key + 1)
    },
  })

  return (
    <Page
      title="Send message"
      description="Send one message to a person or a group."
    >
      <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-[13rem_minmax(0,1fr)]">
        <ToggleGroup
          aria-label="Message type"
          variant="outline"
          className="w-full flex-wrap lg:flex-col lg:items-stretch"
          value={[type.value]}
          onValueChange={([value]) => {
            if (!value) return
            setParams(
              (current) => {
                current.set("type", value)
                return current
              },
              { replace: true }
            )
          }}
        >
          {TYPES.map(({ value, label, icon: Icon }) => (
            <ToggleGroupItem
              key={value}
              value={value}
              className="bg-card aria-pressed:bg-primary aria-pressed:text-primary-foreground lg:justify-start"
            >
              <Icon data-icon="inline-start" />
              {label}
            </ToggleGroupItem>
          ))}
        </ToggleGroup>

        <Card>
          <CardHeader>
            <CardTitle>{type.label}</CardTitle>
            <CardDescription>{type.description}</CardDescription>
          </CardHeader>
          <CardContent>
            <FieldGroup>
              <RecipientField
                value={to}
                onChange={setTo}
                only={type.groupOnly ? "group" : undefined}
              />
              <type.Form
                key={`${type.value}-${formKey}`}
                submit={(run) => send.mutate(run)}
                footer={({ disabled } = {}) => (
                  <SubmitButton
                    className="self-start"
                    icon={SendIcon}
                    pending={send.isPending}
                    disabled={invalid || disabled}
                  >
                    Send
                  </SubmitButton>
                )}
              />
            </FieldGroup>
          </CardContent>
        </Card>
      </div>
    </Page>
  )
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
          const { message_id } = await api.sendText({ phone, message })
          return { id: message_id, content: { text: message } }
        })
      }}
    >
      <TextField label="Message" name="message" multiline required />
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
          const sent = await api.sendMedia(kind, phone, source, { caption })
          return {
            id: sent.message_id,
            content: { text: caption, mediaType: kind },
          }
        })
      }}
    >
      <MediaSourceField accept={accept} onChange={setSource} />
      <TextField label="Caption (optional)" name="caption" />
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
          const sent = await api.sendMedia("audio", phone, source, { ptt })
          return { id: sent.message_id, content: { mediaType: "audio" } }
        })
      }}
    >
      <MediaSourceField accept="audio/*" onChange={setSource} />
      <Field orientation="horizontal">
        <FieldContent>
          <FieldLabel htmlFor={id}>Send as a voice note</FieldLabel>
          <FieldDescription>
            Use an OGG file with Opus audio. Other formats may not play.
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
          const sent = await api.sendMedia("document", phone, source, {
            caption,
            filename,
          })
          return {
            id: sent.message_id,
            content: {
              text: caption || filename || source.file?.name,
              mediaType: "document",
            },
          }
        })
      }}
    >
      <MediaSourceField onChange={setSource} />
      <TextField
        label="File name (optional)"
        name="filename"
        placeholder={source?.file?.name ?? "report.pdf"}
        description="What the recipient sees. Defaults to the original name."
      />
      <TextField label="Caption (optional)" name="caption" />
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
          const sent = await api.sendMedia("sticker", phone, sticker)
          return { id: sent.message_id, content: { text: "Sticker" } }
        })
      }}
    >
      <MediaSourceField
        accept="image/*"
        hint="Uploads are converted to WebP. Links must already point to a WebP file."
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
          const { message_id } = await api.sendLocation({ phone, ...body })
          return {
            id: message_id,
            content: {
              text: `Location: ${name || `${body.latitude}, ${body.longitude}`}`,
            },
          }
        })
      }}
    >
      <div className="grid gap-6 sm:grid-cols-2">
        <TextField
          label="Latitude"
          name="latitude"
          type="number"
          step="any"
          min={-90}
          max={90}
          placeholder="-6.2088"
          required
        />
        <TextField
          label="Longitude"
          name="longitude"
          type="number"
          step="any"
          min={-180}
          max={180}
          placeholder="106.8456"
          required
        />
      </div>
      <TextField label="Name (optional)" name="name" />
      <TextField label="Address (optional)" name="address" />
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
          const { message_id } = await api.sendContact({
            phone: to,
            contact_name,
            contact_phone,
          })
          return {
            id: message_id,
            content: { text: `Contact: ${contact_name}` },
          }
        })
      }}
    >
      <TextField label="Contact name" name="name" required />
      <RecipientField
        label="Contact phone"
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
          const { message_id } = await api.sendPoll({
            phone,
            question,
            options: trimmed,
            selectable_count: multiple ? 0 : 1,
          })
          return { id: message_id, content: { text: `Poll: ${question}` } }
        })
      }}
    >
      <TextField label="Question" name="question" required />
      <StringListField
        legend="Answers"
        itemLabel="Answer"
        values={options}
        onChange={setOptions}
        min={2}
        max={12}
      />
      <Field orientation="horizontal">
        <FieldLabel htmlFor={id}>Allow more than one answer</FieldLabel>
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
          return { content: { text: message } }
        })
      }}
    >
      <PhoneListField
        label="People to mention"
        value={people}
        onChange={setPeople}
      />
      <TextField
        label="Message"
        name="message"
        description="Type @number where the name should appear. Anyone you leave out is added at the end."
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
          return { content: { text: body } }
        })
      }}
    >
      <TextField label="Message" name="body" multiline required />
      <TextField label="Footer (optional)" name="footer" />
      <StringListField
        legend="Buttons"
        itemLabel="Button"
        values={labels}
        onChange={setLabels}
        min={1}
        max={3}
      />
      {footer()}
    </Form>
  )
}
