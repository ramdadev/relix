import { useQuery, useQueryClient } from "@tanstack/react-query"
import { CircleAlertIcon, PlusIcon, QrCodeIcon } from "lucide-react"
import { useEffect, useId, useState } from "react"
import { useNavigate } from "react-router"

import { CopyButton } from "@/components/copy-button"
import { MAX_LABEL_LENGTH } from "@/components/device-label-form"
import { SubmitButton } from "@/components/submit-button"
import {
  Alert,
  AlertAction,
  AlertDescription,
  AlertTitle,
} from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Skeleton } from "@/components/ui/skeleton"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { toast } from "@/components/ui/toast"
import { t } from "@/i18n"
import { api, ApiError } from "@/lib/api"
import { devicePath } from "@/lib/current-device"
import { formatPhone, normalizeRecipient, recipientError } from "@/lib/format"
import { keys, useAction, useDeviceApi } from "@/lib/queries"

type Link = { id: string; label: string; code?: string; knownIds: string[] }

export function AddDeviceDialog() {
  const [open, setOpen] = useState(false)
  const [link, setLink] = useState<Link>()

  function changeOpen(next: boolean) {
    setOpen(next)
    if (next) return
    if (link) discard(link.id)
    setLink(undefined)
  }

  const client = useQueryClient()
  const discard = (id: string) =>
    api
      .removeDevice(id)
      .catch(() => undefined) // It may have linked or expired already.
      .finally(() => client.invalidateQueries({ queryKey: keys.devices }))

  return (
    <Dialog open={open} onOpenChange={changeOpen}>
      <DialogTrigger render={<Button />}>
        <PlusIcon data-icon="inline-start" />
        {t("Add number")}
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("Add a WhatsApp number")}</DialogTitle>
          <DialogDescription>
            {t(
              "On your phone, open WhatsApp, then Settings, then Linked devices."
            )}
          </DialogDescription>
        </DialogHeader>
        {link ? (
          <LinkProgress
            link={link}
            onLinked={() => {
              setLink(undefined)
              setOpen(false)
            }}
            onRestart={() => {
              discard(link.id)
              setLink(undefined)
            }}
          />
        ) : (
          <LinkForm onStart={setLink} />
        )}
      </DialogContent>
    </Dialog>
  )
}

function LinkForm({ onStart }: { onStart: (link: Link) => void }) {
  const id = useId()
  const [label, setLabel] = useState("")
  const [webhook, setWebhook] = useState("")
  const [phone, setPhone] = useState("")
  const phoneError = phone ? recipientError(phone) : undefined

  const start = useAction(
    async (method: "qr" | "code") => {
      const knownIds = (await api.devices()).map((device) => device.id)
      const options = { webhook_url: webhook, label: label.trim() }
      if (method === "qr") {
        const { device_id } = await api.addDevice(options)
        return { id: device_id, label: options.label, knownIds }
      }
      const pairing = await api.pairDevice({
        ...options,
        phone: normalizeRecipient(phone),
      })
      return {
        id: pairing.device_id,
        label: options.label,
        code: pairing.code,
        knownIds,
      }
    },
    { onSuccess: onStart, invalidate: [keys.devices] }
  )

  const optionFields = (name: string) => (
    <>
      <Field>
        <FieldLabel htmlFor={`${id}-${name}-label`}>
          {t("Label (optional)")}
        </FieldLabel>
        <Input
          id={`${id}-${name}-label`}
          value={label}
          maxLength={MAX_LABEL_LENGTH}
          onChange={(event) => setLabel(event.target.value)}
          placeholder={t("Online store")}
        />
        <FieldDescription>
          {t("Shown in the dashboard instead of the number.")}
        </FieldDescription>
      </Field>
      <Field>
        <FieldLabel htmlFor={`${id}-${name}`}>
          {t("Webhook URL (optional)")}
        </FieldLabel>
        <Input
          id={`${id}-${name}`}
          type="url"
          value={webhook}
          onChange={(event) => setWebhook(event.target.value)}
          placeholder="https://example.com/webhook"
        />
        <FieldDescription>
          {t("Leave empty to use the one from Integrations.")}
        </FieldDescription>
      </Field>
    </>
  )

  const submit = (method: "qr" | "code") => (event: React.FormEvent) => {
    event.preventDefault()
    start.mutate(method)
  }

  return (
    <Tabs defaultValue="qr" className="gap-4">
      <TabsList className="w-full">
        <TabsTrigger value="qr">{t("QR code")}</TabsTrigger>
        <TabsTrigger value="code">{t("Pairing code")}</TabsTrigger>
      </TabsList>
      <TabsContent value="qr">
        <form onSubmit={submit("qr")}>
          <FieldGroup>
            {optionFields("qr")}
            <SubmitButton pending={start.isPending} icon={QrCodeIcon}>
              {t("Show QR code")}
            </SubmitButton>
          </FieldGroup>
        </form>
      </TabsContent>
      <TabsContent value="code">
        <form onSubmit={submit("code")}>
          <FieldGroup>
            <Field data-invalid={!!phoneError || undefined}>
              <FieldLabel htmlFor={`${id}-phone`}>
                {t("Phone number")}
              </FieldLabel>
              <Input
                id={`${id}-phone`}
                inputMode="tel"
                value={phone}
                onChange={(event) => setPhone(event.target.value)}
                placeholder="628123456789"
                aria-invalid={!!phoneError || undefined}
                required
              />
              <FieldDescription>
                {phoneError ??
                  t("The number you're linking, with country code.")}
              </FieldDescription>
            </Field>
            {optionFields("code")}
            <SubmitButton
              pending={start.isPending}
              disabled={!!recipientError(phone)}
            >
              {t("Get pairing code")}
            </SubmitButton>
          </FieldGroup>
        </form>
      </TabsContent>
    </Tabs>
  )
}

function LinkProgress({
  link,
  onLinked,
  onRestart,
}: {
  link: Link
  onLinked: () => void
  onRestart: () => void
}) {
  const navigate = useNavigate()
  const client = useQueryClient()
  const device = useDeviceApi(link.id)

  // Once linked, the temporary ID disappears and the phone number takes its place.
  const status = useQuery({
    queryKey: keys.device(link.id, "status"),
    queryFn: async () => {
      try {
        return { pending: await device.status() }
      } catch (error) {
        if (!(error instanceof ApiError && error.status === 404)) throw error
      }
      const devices = await api.devices()
      return {
        linkedId: devices.find(
          (item) => item.phone && !link.knownIds.includes(item.id)
        )?.id,
      }
    },
    refetchInterval: 2_000,
    staleTime: 0,
    gcTime: 0,
  })

  const linked = status.data && !status.data.pending
  const linkedId = status.data?.linkedId

  useEffect(() => {
    if (!linked) return
    client.invalidateQueries({ queryKey: keys.devices }).then(() => {
      toast.add({
        type: "success",
        title: linkedId
          ? t("{name} is linked", { name: link.label || formatPhone(linkedId) })
          : t("Number linked"),
      })
      onLinked()
      navigate(linkedId ? devicePath(linkedId) : "/devices")
    })
    // Runs once, when the link completes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [linked, linkedId])

  if (status.data?.pending && !status.data.pending.connected) {
    return (
      <Alert variant="destructive">
        <CircleAlertIcon />
        <AlertTitle>{t("This link expired")}</AlertTitle>
        <AlertDescription>
          {t("WhatsApp closes it after a few minutes.")}
        </AlertDescription>
        <AlertAction>
          <Button size="xs" variant="outline" onClick={onRestart}>
            {t("Start again")}
          </Button>
        </AlertAction>
      </Alert>
    )
  }

  if (link.code) {
    return (
      <div className="flex flex-col items-center gap-3 py-4 text-center">
        <div className="flex items-center gap-2">
          <span className="font-mono text-3xl font-semibold tracking-widest">
            {link.code}
          </span>
          <CopyButton value={link.code} label={t("Copy pairing code")} />
        </div>
        <FieldDescription className="max-w-xs text-center">
          {t(
            "Choose “Link with phone number instead” in WhatsApp and enter this code."
          )}
        </FieldDescription>
      </div>
    )
  }

  return <QrCode deviceId={link.id} />
}

function toDataUrl(blob: Blob) {
  return new Promise<string>((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(reader.result as string)
    reader.onerror = () => reject(reader.error)
    reader.readAsDataURL(blob)
  })
}

function QrCode({ deviceId }: { deviceId: string }) {
  const device = useDeviceApi(deviceId)
  const { data: src } = useQuery({
    queryKey: keys.device(deviceId, "qr"),
    queryFn: async () => toDataUrl(await device.qr()),
    refetchInterval: ({ state }) => (state.data ? 5_000 : 1_000),
    staleTime: 0,
    gcTime: 0,
    retry: false,
  })

  return (
    <div className="flex flex-col items-center gap-3 text-center">
      {src ? (
        <img
          src={src}
          alt={t("WhatsApp QR code")}
          className="size-64 rounded-xl border"
        />
      ) : (
        <Skeleton className="size-64" />
      )}
      <FieldDescription className="max-w-xs text-center">
        {t("Tap “Link a device” and scan this code. It refreshes by itself.")}
      </FieldDescription>
    </div>
  )
}
