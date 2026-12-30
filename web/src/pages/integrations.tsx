import { useQuery } from "@tanstack/react-query"
import { ChevronDownIcon } from "lucide-react"
import { useId, useState } from "react"

import { Page } from "@/components/page"
import { QueryState } from "@/components/query-state"
import { SubmitButton } from "@/components/submit-button"
import { Badge } from "@/components/ui/badge"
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
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible"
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
import { t } from "@/i18n"
import { api } from "@/lib/api"
import { keys, queryClient, useAction } from "@/lib/queries"
import type {
  Integrations,
  IntegrationsChange,
  WebhookEvent,
} from "@/lib/types"

const EVENTS: { value: WebhookEvent; label: string; description: string }[] = [
  {
    value: "message",
    label: t("Incoming messages"),
    description: t("Text and media that people send to your numbers."),
  },
  {
    value: "presence",
    label: t("Online status"),
    description: t("When someone you watch comes online or goes offline."),
  },
]

const TEMPLATE_EXAMPLE = `{
  "from": "{{.From}}",
  "text": {{printf "%q" .Message}}
}`

export default function IntegrationsPage() {
  const integrations = useQuery({
    queryKey: keys.integrations,
    queryFn: api.integrations,
  })

  return (
    <Page
      title={t("Integrations")}
      description={t(
        "Pass incoming messages on to your own app, Chatwoot or n8n. Changes apply from the next message."
      )}
    >
      <QueryState query={integrations}>
        {(state) => (
          <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-2">
            <WebhookCard
              // Removing the secret keeps other edits that aren't saved yet.
              key={JSON.stringify({ ...state.webhook, secret_set: null })}
              saved={state.webhook}
            />
            <div className="flex min-w-0 flex-col gap-4">
              <ChatwootCard
                key={JSON.stringify({ ...state.chatwoot, api_key_set: null })}
                saved={state.chatwoot}
              />
              <N8nCard
                key={JSON.stringify({ ...state.n8n, api_key_set: null })}
                saved={state.n8n}
              />
            </div>
          </div>
        )}
      </QueryState>
    </Page>
  )
}

function useSave(name: string) {
  return useAction(
    (change: IntegrationsChange) => api.setIntegrations(change),
    {
      success: t("{name} settings saved", { name }),
      // Devices show which webhook they use.
      invalidate: [keys.devices],
      onSuccess: (state) => queryClient.setQueryData(keys.integrations, state),
    }
  )
}

function WebhookCard({ saved }: { saved: Integrations["webhook"] }) {
  const id = useId()
  const [url, setUrl] = useState(saved.url)
  const [secret, setSecret] = useState("")
  const [events, setEvents] = useState<WebhookEvent[]>(
    saved.events.length > 0 ? saved.events : EVENTS.map(({ value }) => value)
  )
  const [template, setTemplate] = useState(saved.template)
  const save = useSave("Webhook")

  return (
    <IntegrationCard
      title="Webhook"
      description={t("Relix posts each event to this address.")}
      on={saved.url !== ""}
    >
      <form
        onSubmit={(event) => {
          event.preventDefault()
          save.mutate(
            {
              webhook: {
                url,
                // All events also covers the ones a later version adds.
                events: events.length === EVENTS.length ? [] : events,
                template,
                ...(secret.trim() && { secret }),
              },
            },
            { onSuccess: () => setSecret("") }
          )
        }}
      >
        <FieldGroup>
          <UrlField
            label={t("Webhook URL")}
            description={t(
              "For every number without its own webhook, which you set under Devices. Leave empty to send nothing for the others."
            )}
            placeholder="https://example.com/webhook"
            value={url}
            onChange={setUrl}
          />
          <SecretField
            label={t("Signing secret (optional)")}
            description={t(
              "Relix signs each request with it, so your app can check that it came from here."
            )}
            saved={saved.secret_set}
            value={secret}
            onChange={setSecret}
            onRemove={() => save.mutate({ webhook: { secret: "" } })}
          />
          {EVENTS.map(({ value, label, description }) => {
            const on = events.includes(value)
            return (
              <Field key={value} orientation="horizontal">
                <FieldContent>
                  <FieldLabel htmlFor={`${id}-${value}`}>{label}</FieldLabel>
                  <FieldDescription>{description}</FieldDescription>
                </FieldContent>
                <Switch
                  id={`${id}-${value}`}
                  checked={on}
                  // To send nothing at all, there is the empty URL.
                  disabled={on && events.length === 1}
                  onCheckedChange={(next) =>
                    setEvents(
                      next
                        ? [...events, value]
                        : events.filter((item) => item !== value)
                    )
                  }
                />
              </Field>
            )
          })}
          <Collapsible defaultOpen={saved.template !== ""}>
            <CollapsibleTrigger
              render={
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  className="group/more -ml-2"
                />
              }
            >
              {t("Custom format")}
              <ChevronDownIcon
                data-icon="inline-end"
                className="transition-transform group-data-panel-open/more:rotate-180"
              />
            </CollapsibleTrigger>
            <CollapsibleContent>
              <Field className="pt-4">
                <FieldLabel htmlFor={`${id}-template`}>
                  {t("Template")}
                </FieldLabel>
                <Textarea
                  id={`${id}-template`}
                  rows={6}
                  className="max-h-96 font-mono"
                  spellCheck={false}
                  value={template}
                  placeholder={TEMPLATE_EXAMPLE}
                  onChange={(event) => setTemplate(event.target.value)}
                />
                <FieldDescription>
                  {t(
                    "A Go template for the request body. Leave empty for the standard JSON."
                  )}
                </FieldDescription>
              </Field>
            </CollapsibleContent>
          </Collapsible>
          <FieldDescription>
            {t(
              "The secret, events and format also apply to numbers with their own webhook."
            )}
          </FieldDescription>
          <SubmitButton className="self-start" pending={save.isPending}>
            {t("Save")}
          </SubmitButton>
        </FieldGroup>
      </form>
    </IntegrationCard>
  )
}

function ChatwootCard({ saved }: { saved: Integrations["chatwoot"] }) {
  const id = useId()
  const [url, setUrl] = useState(saved.url)
  const [apiKey, setApiKey] = useState("")
  const [account, setAccount] = useState(String(saved.account_id || ""))
  const [inbox, setInbox] = useState(String(saved.inbox_id || ""))
  const save = useSave("Chatwoot")
  const keySaved = saved.api_key_set && sameUrl(url, saved.url)

  return (
    <IntegrationCard
      title="Chatwoot"
      description={t(
        "Incoming texts open a conversation in your Chatwoot inbox."
      )}
      on={saved.url !== ""}
    >
      <form
        onSubmit={(event) => {
          event.preventDefault()
          save.mutate(
            {
              chatwoot: {
                url,
                account_id: Number(account),
                inbox_id: Number(inbox),
                ...(apiKey.trim() && { api_key: apiKey }),
              },
            },
            { onSuccess: () => setApiKey("") }
          )
        }}
      >
        <FieldGroup>
          <UrlField
            label={t("Chatwoot address")}
            placeholder="https://chatwoot.example.com"
            value={url}
            required
            onChange={setUrl}
          />
          <SecretField
            label={t("API token")}
            description={t("From an agent bot in the Chatwoot settings.")}
            saved={keySaved}
            required={!keySaved}
            value={apiKey}
            onChange={setApiKey}
          />
          <div className="grid grid-cols-2 gap-4">
            <Field>
              <FieldLabel htmlFor={`${id}-account`}>
                {t("Account ID")}
              </FieldLabel>
              <Input
                id={`${id}-account`}
                type="number"
                min={1}
                required
                value={account}
                onChange={(event) => setAccount(event.target.value)}
              />
            </Field>
            <Field>
              <FieldLabel htmlFor={`${id}-inbox`}>{t("Inbox ID")}</FieldLabel>
              <Input
                id={`${id}-inbox`}
                type="number"
                min={1}
                required
                value={inbox}
                onChange={(event) => setInbox(event.target.value)}
              />
            </Field>
          </div>
          <SaveOrTurnOff
            on={saved.url !== ""}
            pending={save.isPending}
            onTurnOff={() => save.mutate({ chatwoot: { url: "" } })}
          />
        </FieldGroup>
      </form>
    </IntegrationCard>
  )
}

function N8nCard({ saved }: { saved: Integrations["n8n"] }) {
  const [url, setUrl] = useState(saved.webhook_url)
  const [apiKey, setApiKey] = useState("")
  const save = useSave("n8n")
  const keySaved = saved.api_key_set && sameUrl(url, saved.webhook_url)

  return (
    <IntegrationCard
      title="n8n"
      description={t(
        "Incoming texts start a workflow with n8n's WhatsApp trigger."
      )}
      on={saved.webhook_url !== ""}
    >
      <form
        onSubmit={(event) => {
          event.preventDefault()
          save.mutate(
            {
              n8n: {
                webhook_url: url,
                ...(apiKey.trim() && { api_key: apiKey }),
              },
            },
            { onSuccess: () => setApiKey("") }
          )
        }}
      >
        <FieldGroup>
          <UrlField
            label={t("n8n webhook URL")}
            placeholder="https://n8n.example.com/webhook/abc123"
            value={url}
            required
            onChange={setUrl}
          />
          <SecretField
            label={t("API key (optional)")}
            description={t("Sent as the X-N8N-API-KEY header.")}
            saved={keySaved}
            value={apiKey}
            onChange={setApiKey}
            onRemove={() => save.mutate({ n8n: { api_key: "" } })}
          />
          <SaveOrTurnOff
            on={saved.webhook_url !== ""}
            pending={save.isPending}
            onTurnOff={() => save.mutate({ n8n: { webhook_url: "" } })}
          />
        </FieldGroup>
      </form>
    </IntegrationCard>
  )
}

function IntegrationCard({
  title,
  description,
  on,
  children,
}: {
  title: string
  description: string
  on: boolean
  children: React.ReactNode
}) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>{title}</CardTitle>
        <CardDescription>{description}</CardDescription>
        <CardAction>
          <Badge variant={on ? "default" : "outline"}>
            {on ? t("On") : t("Off")}
          </Badge>
        </CardAction>
      </CardHeader>
      <CardContent>{children}</CardContent>
    </Card>
  )
}

// The server forgets a key when it would go to another address.
const sameUrl = (a: string, b: string) =>
  a.trim().replace(/\/+$/, "") === b.trim().replace(/\/+$/, "")

function UrlField({
  label,
  description,
  onChange,
  ...props
}: {
  label: string
  description?: string
  value: string
  placeholder: string
  required?: boolean
  onChange: (value: string) => void
}) {
  const id = useId()
  return (
    <Field>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <Input
        id={id}
        type="url"
        pattern="https?://.+"
        title={t("Starts with http:// or https://")}
        autoComplete="off"
        onChange={(event) => onChange(event.target.value)}
        {...props}
      />
      {description && <FieldDescription>{description}</FieldDescription>}
    </Field>
  )
}

/** A saved secret can be replaced or removed, but the server never shows it. */
function SecretField({
  label,
  description,
  saved,
  value,
  required,
  onChange,
  onRemove,
}: {
  label: string
  description: string
  saved: boolean
  value: string
  required?: boolean
  onChange: (value: string) => void
  onRemove?: () => void
}) {
  const id = useId()
  return (
    <Field>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <div className="flex gap-2">
        <Input
          id={id}
          type="password"
          autoComplete="new-password"
          placeholder={saved ? t("Saved. Type a new one to replace it") : ""}
          value={value}
          required={required}
          onChange={(event) => onChange(event.target.value)}
        />
        {saved && onRemove && (
          <Button type="button" variant="outline" onClick={onRemove}>
            {t("Remove")}
          </Button>
        )}
      </div>
      <FieldDescription>{description}</FieldDescription>
    </Field>
  )
}

function SaveOrTurnOff({
  on,
  pending,
  onTurnOff,
}: {
  on: boolean
  pending: boolean
  onTurnOff: () => void
}) {
  return (
    <div className="flex gap-2">
      <SubmitButton pending={pending}>
        {on ? t("Save") : t("Save and turn on")}
      </SubmitButton>
      {on && (
        <Button
          type="button"
          variant="outline"
          disabled={pending}
          onClick={onTurnOff}
        >
          {t("Turn off")}
        </Button>
      )}
    </div>
  )
}
