import { useQuery } from "@tanstack/react-query"
import { KeyRoundIcon, PlusIcon, Trash2Icon } from "lucide-react"
import { useId, useState } from "react"
import { useNavigate } from "react-router"

import { ConfirmDialog } from "@/components/confirm-dialog"
import { CopyButton } from "@/components/copy-button"
import { DeviceLabelForm } from "@/components/device-label-form"
import { DeviceWebhookForm } from "@/components/device-webhook-form"
import { Page } from "@/components/page"
import { EmptyState, QueryState } from "@/components/query-state"
import { DeviceStatusBadge } from "@/components/status-badge"
import { SubmitButton } from "@/components/submit-button"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardAction,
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
import {
  Item,
  ItemActions,
  ItemContent,
  ItemDescription,
  ItemGroup,
  ItemTitle,
} from "@/components/ui/item"
import { t } from "@/i18n"
import { api } from "@/lib/api"
import { useDeviceId } from "@/lib/current-device"
import { formatDate, formatPhone } from "@/lib/format"
import { keys, useAction, useDevice, useDeviceApi } from "@/lib/queries"
import type { DeviceKey } from "@/lib/types"

export default function DeviceSettingsPage() {
  return (
    <Page
      title={t("Device settings")}
      description={t("Connection and API access for this number.")}
    >
      <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-2">
        <div className="flex flex-col gap-4">
          <ConnectionCard />
          <WebhookCard />
          <ProxyCard />
          <RemoveCard />
        </div>
        <KeysCard />
      </div>
    </Page>
  )
}

function ConnectionCard() {
  const deviceId = useDeviceId()
  const device = useDevice(deviceId)

  return (
    <Card>
      <CardHeader>
        <CardTitle className="tabular-nums">{formatPhone(deviceId)}</CardTitle>
        <CardAction>
          {device && <DeviceStatusBadge device={device} />}
        </CardAction>
      </CardHeader>
      <CardContent>
        {device && <DeviceLabelForm key={device.label} device={device} />}
      </CardContent>
    </Card>
  )
}

function WebhookCard() {
  const device = useDevice(useDeviceId())

  return (
    <Card>
      <CardHeader>
        <CardTitle>Webhook</CardTitle>
        <CardDescription>
          {t("Relix sends this number's incoming messages to this address.")}
        </CardDescription>
      </CardHeader>
      <CardContent>
        {device && (
          <DeviceWebhookForm
            key={`${device.id} ${device.webhook_default} ${device.webhook_url}`}
            device={device}
          />
        )}
      </CardContent>
    </Card>
  )
}

function ProxyCard() {
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const proxy = useQuery({
    queryKey: keys.device(deviceId, "proxy"),
    queryFn: device.proxy,
    select: (data) => data.proxy_url,
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Proxy")}</CardTitle>
        <CardDescription>
          {t("Route this number's WhatsApp connection through a proxy.")}
        </CardDescription>
      </CardHeader>
      <CardContent>
        <QueryState query={proxy} rows={1}>
          {(url) => <ProxyForm key={url} current={url} />}
        </QueryState>
      </CardContent>
    </Card>
  )
}

function ProxyForm({ current }: { current: string }) {
  const id = useId()
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const [url, setUrl] = useState(current)
  const save = useAction((next: string) => device.setProxy(next), {
    success: (_, next) => (next ? t("Proxy saved") : t("Proxy removed")),
    invalidate: [keys.device(deviceId, "proxy")],
  })

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault()
        save.mutate(url.trim())
      }}
    >
      <FieldGroup>
        <Field>
          <FieldLabel htmlFor={id}>{t("Proxy URL")}</FieldLabel>
          <Input
            id={id}
            value={url}
            placeholder="socks5://user:password@host:1080"
            pattern="(https?|socks5)://.+"
            title={t("Starts with http://, https:// or socks5://")}
            autoComplete="off"
            onChange={(event) => setUrl(event.target.value)}
            required
          />
          <FieldDescription>
            {t("HTTP, HTTPS or SOCKS5. Used from the next reconnect.")}
          </FieldDescription>
        </Field>
        <div className="flex gap-2">
          <SubmitButton
            pending={save.isPending}
            disabled={!url.trim() || url.trim() === current}
          >
            {t("Save")}
          </SubmitButton>
          {current && (
            <Button
              type="button"
              variant="outline"
              disabled={save.isPending}
              onClick={() => save.mutate("")}
            >
              {t("Remove proxy")}
            </Button>
          )}
        </div>
      </FieldGroup>
    </form>
  )
}

function KeysCard() {
  const id = useId()
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const [label, setLabel] = useState("")
  const queryKey = keys.device(deviceId, "keys")
  const deviceKeys = useQuery({ queryKey, queryFn: device.keys })
  const create = useAction(() => device.createKey(label.trim()), {
    success: t("API key created"),
    invalidate: [queryKey],
    onSuccess: () => setLabel(""),
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("API keys")}</CardTitle>
        <CardDescription>
          {t(
            "Each key only works for this number. Send it in the X-API-Key header."
          )}
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-6">
        <form
          onSubmit={(event) => {
            event.preventDefault()
            create.mutate()
          }}
        >
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor={id}>{t("Key label")}</FieldLabel>
              <Input
                id={id}
                placeholder={t("Website checkout")}
                value={label}
                onChange={(event) => setLabel(event.target.value)}
                required
              />
            </Field>
            <SubmitButton
              className="self-start"
              icon={PlusIcon}
              pending={create.isPending}
              disabled={!label.trim()}
            >
              {t("Create key")}
            </SubmitButton>
          </FieldGroup>
        </form>
        <QueryState query={deviceKeys} rows={2}>
          {(items) =>
            items.length === 0 ? (
              <EmptyState
                icon={KeyRoundIcon}
                title={t("No keys yet")}
                description={t(
                  "Create one for each app that uses this number."
                )}
              />
            ) : (
              <ItemGroup>
                {items.map((item) => (
                  <KeyItem key={item.key} item={item} />
                ))}
              </ItemGroup>
            )
          }
        </QueryState>
      </CardContent>
    </Card>
  )
}

function KeyItem({ item }: { item: DeviceKey }) {
  const revoke = useAction(() => api.revokeKey(item.key), {
    success: t("API key revoked"),
    invalidate: [keys.device(item.device_id, "keys")],
  })
  const label = item.label || t("Unnamed key")

  return (
    <Item variant="outline">
      <ItemContent className="min-w-0">
        <ItemTitle>{label}</ItemTitle>
        <ItemDescription>
          <span className="font-mono">{item.key.slice(0, 6)}…</span>
          {" · "}
          {t("Created {date}", { date: formatDate(item.created_at) })}
        </ItemDescription>
      </ItemContent>
      <ItemActions>
        <CopyButton
          value={item.key}
          label={t("Copy {name}", { name: label })}
        />
        <ConfirmDialog
          trigger={
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={t("Revoke {name}", { name: label })}
            >
              <Trash2Icon />
            </Button>
          }
          title={t("Revoke “{name}”?", { name: label })}
          description={t("Apps using this key stop working right away.")}
          action={t("Revoke key")}
          onConfirm={() => revoke.mutateAsync()}
        />
      </ItemActions>
    </Item>
  )
}

function RemoveCard() {
  const deviceId = useDeviceId()
  const device = useDevice(deviceId)
  const navigate = useNavigate()
  const remove = useAction(() => api.removeDevice(deviceId), {
    success: t("Number removed"),
    invalidate: [keys.devices],
    onSuccess: () => navigate("/devices"),
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Remove this number")}</CardTitle>
        <CardDescription>
          {t(
            "Signs the server out of the account and deletes its messages from Relix."
          )}
        </CardDescription>
        <CardAction>
          <ConfirmDialog
            trigger={<Button variant="destructive">{t("Remove")}</Button>}
            title={t("Remove {name}?", {
              name: device?.label || formatPhone(deviceId),
            })}
            description={t(
              "This signs the server out of the account and deletes its messages from Relix. They stay on the phone. To use the number again, you'll have to link it again."
            )}
            action={t("Remove")}
            onConfirm={() => remove.mutateAsync()}
          />
        </CardAction>
      </CardHeader>
    </Card>
  )
}
