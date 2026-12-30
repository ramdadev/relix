import { useId, useState } from "react"
import { Link } from "react-router"

import { SubmitButton } from "@/components/submit-button"
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { t, tx } from "@/i18n"
import { keys, useAction, useDeviceApi } from "@/lib/queries"
import type { Device } from "@/lib/types"

export function DeviceWebhookForm({
  device,
  onDone,
}: {
  device: Device
  onDone?: () => void
}) {
  const id = useId()
  const api = useDeviceApi(device.id)
  const current = device.webhook_default ? "" : (device.webhook_url ?? "")
  const [url, setUrl] = useState(current)
  const next = url.trim()

  const save = useAction(() => api.setWebhook(next), {
    success: next ? t("Webhook saved") : t("Webhook removed"),
    invalidate: [keys.devices],
    onSuccess: onDone,
  })

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault()
        save.mutate()
      }}
    >
      <FieldGroup>
        <Field>
          <FieldLabel htmlFor={id}>{t("Webhook URL")}</FieldLabel>
          <Input
            id={id}
            type="url"
            value={url}
            placeholder="https://example.com/webhook"
            pattern="https?://.+"
            title={t("Starts with http:// or https://")}
            autoComplete="off"
            onChange={(event) => setUrl(event.target.value)}
          />
          <FieldDescription className="wrap-anywhere">
            {device.webhook_default && device.webhook_url
              ? tx(
                  "Empty, so this number uses the webhook from {link}: {url}",
                  {
                    link: <Link to="/integrations">{t("Integrations")}</Link>,
                    url: device.webhook_url,
                  }
                )
              : tx(
                  "Leave empty to use the webhook from {link}, if there is one.",
                  { link: <Link to="/integrations">{t("Integrations")}</Link> }
                )}
          </FieldDescription>
        </Field>
        <SubmitButton
          className="self-start"
          pending={save.isPending}
          disabled={next === current}
        >
          {t("Save webhook")}
        </SubmitButton>
      </FieldGroup>
    </form>
  )
}
