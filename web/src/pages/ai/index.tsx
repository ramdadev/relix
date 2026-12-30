import { CircleAlertIcon } from "lucide-react"
import { useId, useState } from "react"

import { Page } from "@/components/page"
import { QueryState } from "@/components/query-state"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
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
import { t, translateError } from "@/i18n"
import { api } from "@/lib/api"
import { deviceName, formatDateTime, formatPhone } from "@/lib/format"
import { keys, queryClient, useAction, useAi, useDevices } from "@/lib/queries"
import type { AiChange, AiState } from "@/lib/types"
import { withDraft, withoutUndefined } from "@/pages/ai/draft"
import { SettingsCard } from "@/pages/ai/settings-card"
import { SkillsCard } from "@/pages/ai/skills-card"
import { TryCard } from "@/pages/ai/try-card"

const showState = (state: AiState) => queryClient.setQueryData(keys.ai, state)

export default function AiPage() {
  const ai = useAi()

  return (
    <Page
      title={t("AI auto-reply")}
      description={t("Let an AI answer the messages your numbers receive.")}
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
        <SkillsCard />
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
      enabled ? t("Auto-reply is on") : t("Auto-reply is off"),
    onSuccess: showState,
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Status")}</CardTitle>
        <CardDescription>
          {replies === 0
            ? t("No replies since the server started.")
            : t("{count} replies since the server started.", {
                count: replies,
              })}
          {last_reply_at &&
            ` ${t("Last one: {time}.", { time: formatDateTime(last_reply_at) })}`}
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        <Field
          orientation="horizontal"
          data-disabled={(!ready && !state.enabled) || undefined}
        >
          <FieldContent>
            <FieldLabel htmlFor={id}>
              {t("Answer messages automatically")}
            </FieldLabel>
            <FieldDescription>
              {ready || state.enabled
                ? t("Takes effect right away for every number that is on.")
                : t("Choose a provider and model below first.")}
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
            <AlertTitle>{t("The last message got no reply")}</AlertTitle>
            <AlertDescription className="break-words">
              {translateError(last_error)}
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
        <CardTitle>{t("Numbers")}</CardTitle>
        <CardDescription>
          {t("Choose which numbers answer. New ones start switched on.")}
        </CardDescription>
      </CardHeader>
      <CardContent>
        <QueryState query={devices} rows={2}>
          {(items) => {
            const linked = items.filter((device) => device.phone)
            if (linked.length === 0)
              return (
                <FieldDescription>
                  {t("No numbers are linked yet.")}
                </FieldDescription>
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
