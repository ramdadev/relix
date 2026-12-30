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
    success: next ? "Webhook saved" : "Webhook removed",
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
          <FieldLabel htmlFor={id}>Webhook URL</FieldLabel>
          <Input
            id={id}
            type="url"
            value={url}
            placeholder="https://example.com/webhook"
            pattern="https?://.+"
            title="Starts with http:// or https://"
            autoComplete="off"
            onChange={(event) => setUrl(event.target.value)}
          />
          <FieldDescription className="wrap-anywhere">
            {device.webhook_default && device.webhook_url ? (
              <>
                Empty, so this number uses the webhook from{" "}
                <Link to="/integrations">Integrations</Link>:{" "}
                {device.webhook_url}
              </>
            ) : (
              <>
                Leave empty to use the webhook from{" "}
                <Link to="/integrations">Integrations</Link>, if there is one.
              </>
            )}
          </FieldDescription>
        </Field>
        <SubmitButton
          className="self-start"
          pending={save.isPending}
          disabled={next === current}
        >
          Save webhook
        </SubmitButton>
      </FieldGroup>
    </form>
  )
}
