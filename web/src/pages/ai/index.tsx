import { CircleAlertIcon, RotateCcwIcon } from "lucide-react"
import { useId, useState } from "react"

import { ConfirmDialog } from "@/components/confirm-dialog"
import { Page } from "@/components/page"
import { QueryState } from "@/components/query-state"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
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
import { Switch } from "@/components/ui/switch"
import { api } from "@/lib/api"
import {
  deviceName,
  formatDateTime,
  formatNumber,
  formatPhone,
} from "@/lib/format"
import { keys, queryClient, useAction, useAi, useDevices } from "@/lib/queries"
import type { AiChange, AiState } from "@/lib/types"
import { withDraft, withoutUndefined } from "@/pages/ai/draft"
import { SettingsCard } from "@/pages/ai/settings-card"
import { TryCard } from "@/pages/ai/try-card"

const showState = (state: AiState) => queryClient.setQueryData(keys.ai, state)

export default function AiPage() {
  const ai = useAi()

  return (
    <Page
      title="AI auto-reply"
      description="Let an AI answer the messages your numbers receive."
      actions={
        ai.data?.source === "dashboard" && ai.data.has_config && <ResetButton />
      }
    >
      <QueryState query={ai}>
        {(state) => <AiSettingsView state={state} />}
      </QueryState>
    </Page>
  )
}

function AiSettingsView({ state }: { state: AiState }) {
  const [draft, setDraft] = useState<AiChange>({})
  const current = withDraft(state, draft)

  return (
    <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-2">
      <div className="flex min-w-0 flex-col gap-4">
        <StatusCard state={state} />
        <SettingsCard
          // Going back to relix.yaml replaces everything in the form.
          key={state.source}
          state={state}
          current={current}
          draft={draft}
          onDraft={(next) => setDraft(withoutUndefined(next))}
          onSaved={(saved) => {
            showState(saved)
            setDraft({})
          }}
        />
      </div>
      <div className="flex min-w-0 flex-col gap-4">
        <TryCard current={current} />
        <NumbersCard state={state} />
      </div>
    </div>
  )
}

function StatusCard({ state }: { state: AiState }) {
  const id = useId()
  const { replies, last_reply_at, last_error, last_error_at } = state.status
  const ready = withDraft(state, {}).ready
  const toggle = useAction((enabled: boolean) => api.setAi({ enabled }), {
    success: (_, enabled) =>
      enabled ? "Auto-reply is on" : "Auto-reply is off",
    onSuccess: showState,
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle>Status</CardTitle>
        <CardDescription>
          {replies === 0
            ? "No replies since the server started."
            : `${formatNumber(replies)} ${replies === 1 ? "reply" : "replies"} since the server started.`}
          {last_reply_at && ` Last one: ${formatDateTime(last_reply_at)}.`}
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        <Field
          orientation="horizontal"
          data-disabled={(!ready && !state.enabled) || undefined}
        >
          <FieldContent>
            <FieldLabel htmlFor={id}>Answer messages automatically</FieldLabel>
            <FieldDescription>
              {ready || state.enabled
                ? "Takes effect right away for every number that is on."
                : "Choose a provider and model below first."}
            </FieldDescription>
          </FieldContent>
          <Switch
            id={id}
            checked={state.enabled}
            disabled={(!ready && !state.enabled) || toggle.isPending}
            onCheckedChange={(enabled) => toggle.mutate(enabled)}
          />
        </Field>
        {last_error && (
          <Alert variant="destructive">
            <CircleAlertIcon />
            <AlertTitle>The last message got no reply</AlertTitle>
            <AlertDescription className="break-words">
              {last_error}
              {last_error_at && ` (${formatDateTime(last_error_at)})`}
            </AlertDescription>
          </Alert>
        )}
      </CardContent>
    </Card>
  )
}

function NumbersCard({ state }: { state: AiState }) {
  const id = useId()
  const devices = useDevices()
  const off = state.disabled_devices
  const save = useAction(
    (disabled_devices: string[]) => api.setAi({ disabled_devices }),
    { onSuccess: showState }
  )

  return (
    <Card>
      <CardHeader>
        <CardTitle>Numbers</CardTitle>
        <CardDescription>
          Choose which numbers answer. New ones start switched on.
        </CardDescription>
      </CardHeader>
      <CardContent>
        <QueryState query={devices} rows={2}>
          {(items) => {
            const linked = items.filter((device) => device.phone)
            if (linked.length === 0)
              return (
                <FieldDescription>No numbers are linked yet.</FieldDescription>
              )
            return (
              <FieldGroup>
                {linked.map((device) => (
                  <Field key={device.id} orientation="horizontal">
                    <FieldContent>
                      <FieldLabel htmlFor={`${id}-${device.id}`}>
                        {deviceName(device)}
                      </FieldLabel>
                      {device.label && (
                        <FieldDescription className="tabular-nums">
                          {formatPhone(device.phone ?? device.id)}
                        </FieldDescription>
                      )}
                    </FieldContent>
                    <Switch
                      id={`${id}-${device.id}`}
                      checked={!off.includes(device.id)}
                      disabled={save.isPending}
                      onCheckedChange={(on) =>
                        save.mutate(
                          on
                            ? off.filter((item) => item !== device.id)
                            : [...off, device.id]
                        )
                      }
                    />
                  </Field>
                ))}
              </FieldGroup>
            )
          }}
        </QueryState>
      </CardContent>
    </Card>
  )
}

function ResetButton() {
  const reset = useAction(api.resetAi, {
    success: "Using relix.yaml again",
    onSuccess: showState,
  })
  return (
    <ConfirmDialog
      title="Use relix.yaml again?"
      description="This deletes the AI settings saved in the dashboard, including the API key, and uses ai_reply from relix.yaml."
      action="Delete saved settings"
      onConfirm={() => reset.mutateAsync()}
      trigger={
        <Button variant="outline">
          <RotateCcwIcon data-icon="inline-start" />
          Use relix.yaml again
        </Button>
      }
    />
  )
}
