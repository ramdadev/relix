import { useQuery, useQueryClient } from "@tanstack/react-query"
import { useId, useState } from "react"

import { Page } from "@/components/page"
import { PhotoButton } from "@/components/photo-button"
import { QueryState } from "@/components/query-state"
import { SubmitButton } from "@/components/submit-button"
import { ContactAvatar } from "@/components/contact-avatar"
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
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { t } from "@/i18n"
import { useDeviceId } from "@/lib/current-device"
import { formatPhone } from "@/lib/format"
import { toProfileJpeg } from "@/lib/image"
import { keys, useAction, useDevice, useDeviceApi } from "@/lib/queries"
import type { PrivacyKey, PrivacySettings } from "@/lib/types"

export default function ProfilePage() {
  return (
    <Page
      title={t("Profile & privacy")}
      description={t("What other people see about this number.")}
    >
      <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-2">
        <ProfileCard />
        <PrivacyCard />
      </div>
    </Page>
  )
}

function ProfileCard() {
  const id = useId()
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const label = useDevice(deviceId)?.label
  const [about, setAbout] = useState("")

  const avatarKey = keys.device(deviceId, "avatar")
  const avatar = useQuery({
    queryKey: avatarKey,
    queryFn: () => device.avatar(),
  })
  const setPhoto = useAction(
    async (file: File) => device.setAvatar(await toProfileJpeg(file)),
    { success: t("Photo updated"), invalidate: [avatarKey] }
  )
  const saveAbout = useAction(() => device.setAbout(about.trim()), {
    success: t("About text updated"),
    onSuccess: () => setAbout(""),
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Profile")}</CardTitle>
      </CardHeader>
      <CardContent>
        <form
          onSubmit={(event) => {
            event.preventDefault()
            saveAbout.mutate()
          }}
        >
          <FieldGroup>
            <div className="flex items-center gap-4">
              <ContactAvatar
                className="size-20 text-lg"
                jid={deviceId}
                name={label || deviceId}
                src={avatar.data?.url || undefined}
                alt={t("Current profile photo")}
              />
              <div className="flex flex-col items-start gap-2">
                <div className="tabular-nums">
                  <div className="font-medium">
                    {label || formatPhone(deviceId)}
                  </div>
                  {label && (
                    <div className="text-sm text-muted-foreground">
                      {formatPhone(deviceId)}
                    </div>
                  )}
                </div>
                <PhotoButton
                  pending={setPhoto.isPending}
                  onPick={(file) => setPhoto.mutate(file)}
                >
                  {t("Change photo")}
                </PhotoButton>
              </div>
            </div>
            <Field>
              <FieldLabel htmlFor={id}>{t("New About text")}</FieldLabel>
              <Input
                id={id}
                value={about}
                maxLength={139}
                onChange={(event) => setAbout(event.target.value)}
                required
              />
              <FieldDescription>
                {t("Replaces the current text, which can't be shown here.")}
              </FieldDescription>
            </Field>
            <SubmitButton
              className="self-start"
              pending={saveAbout.isPending}
              disabled={!about.trim()}
            >
              {t("Update About")}
            </SubmitButton>
          </FieldGroup>
        </form>
      </CardContent>
    </Card>
  )
}

const OPTION_LABELS: Record<string, string> = {
  all: t("Everyone"),
  contacts: t("My contacts"),
  contact_blacklist: t("My contacts except…"),
  none: t("Nobody"),
  match_last_seen: t("Same as last seen"),
  known: t("People I know"),
}

const AUDIENCE = ["all", "contacts", "contact_blacklist", "none"]

const PRIVACY_FIELDS: {
  key: PrivacyKey
  label: string
  description?: string
  options: string[]
}[] = [
  { key: "last_seen", label: t("Last seen"), options: AUDIENCE },
  { key: "online", label: t("Online"), options: ["all", "match_last_seen"] },
  { key: "profile", label: t("Profile photo"), options: AUDIENCE },
  { key: "status", label: t("About"), options: AUDIENCE },
  {
    key: "read_receipts",
    label: t("Read receipts"),
    description: t("Turning these off also hides other people's from you."),
    options: ["all", "none"],
  },
  { key: "group_add", label: t("Who can add me to groups"), options: AUDIENCE },
  { key: "call_add", label: t("Who can call me"), options: ["all", "known"] },
  {
    key: "messages",
    label: t("Who can message me"),
    options: ["all", "contacts"],
  },
]

function PrivacyCard() {
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const client = useQueryClient()
  const queryKey = keys.device(deviceId, "privacy")
  const privacy = useQuery({ queryKey, queryFn: device.privacy })
  const save = useAction(
    (change: Partial<PrivacySettings>) => device.setPrivacy(change),
    {
      success: t("Privacy setting saved"),
      onSuccess: (settings) => client.setQueryData(queryKey, settings),
    }
  )

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Privacy")}</CardTitle>
        <CardDescription>
          {t(
            "Changes apply right away. Exceptions to “My contacts except…” are managed on the phone."
          )}
        </CardDescription>
      </CardHeader>
      <CardContent>
        <QueryState query={privacy} rows={PRIVACY_FIELDS.length}>
          {(settings) => (
            <FieldGroup>
              {PRIVACY_FIELDS.map(({ key, ...field }) => (
                <PrivacyField
                  key={key}
                  {...field}
                  value={settings[key]}
                  disabled={save.isPending}
                  onChange={(value) => save.mutate({ [key]: value })}
                />
              ))}
            </FieldGroup>
          )}
        </QueryState>
      </CardContent>
    </Card>
  )
}

function PrivacyField({
  label,
  description,
  options,
  value,
  disabled,
  onChange,
}: {
  label: string
  description?: string
  options: string[]
  value: string
  disabled: boolean
  onChange: (value: string) => void
}) {
  const id = useId()
  const values =
    options.includes(value) || !value ? options : [...options, value]
  const items = values.map((option) => ({
    value: option,
    label: OPTION_LABELS[option] ?? option,
  }))

  return (
    <Field orientation="horizontal">
      {description ? (
        <FieldContent>
          <FieldLabel htmlFor={id}>{label}</FieldLabel>
          <FieldDescription>{description}</FieldDescription>
        </FieldContent>
      ) : (
        <FieldLabel htmlFor={id}>{label}</FieldLabel>
      )}
      <Select
        items={items}
        value={value || null}
        disabled={disabled}
        onValueChange={(next) => next && next !== value && onChange(next)}
      >
        <SelectTrigger id={id} className="w-48">
          <SelectValue placeholder={t("Not set")} />
        </SelectTrigger>
        <SelectContent>
          <SelectGroup>
            {items.map((item) => (
              <SelectItem key={item.value} value={item.value}>
                {item.label}
              </SelectItem>
            ))}
          </SelectGroup>
        </SelectContent>
      </Select>
    </Field>
  )
}
