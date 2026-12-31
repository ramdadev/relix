import { useQuery } from "@tanstack/react-query"
import { ChevronDownIcon, CircleAlertIcon } from "lucide-react"
import { useId, useState } from "react"

import { CopyButton } from "@/components/copy-button"
import { Page } from "@/components/page"
import { QueryState } from "@/components/query-state"
import { SubmitButton } from "@/components/submit-button"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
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
import { Checkbox } from "@/components/ui/checkbox"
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
  FieldLegend,
  FieldSet,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Switch } from "@/components/ui/switch"
import { WebhookTemplateField } from "@/components/webhook-template-field"
import { t, translateError } from "@/i18n"
import { api } from "@/lib/api"
import { formatDateTime } from "@/lib/format"
import { keys, queryClient, useAction } from "@/lib/queries"
import type {
  Integrations,
  IntegrationsChange,
  WebhookEvent,
} from "@/lib/types"
import { cn } from "@/lib/utils"

const EVENTS: { value: WebhookEvent; label: string; description: string }[] = [
  {
    value: "message",
    label: t("Incoming messages"),
    description: t(
      "Text, media and everything else people send to your numbers."
    ),
  },
  {
    value: "message_sent",
    label: t("Sent messages"),
    description: t("From the phone, the dashboard, the API or the AI."),
  },
  {
    value: "receipt",
    label: t("Delivered and read"),
    description: t("When people get, read or play what you sent."),
  },
  {
    value: "message_edited",
    label: t("Edits"),
    description: t("The new text of a changed message."),
  },
  {
    value: "message_deleted",
    label: t("Deletions"),
    description: t("When a message is deleted for everyone."),
  },
  {
    value: "reaction",
    label: t("Reactions"),
    description: t("An emoji on a message, or taken back."),
  },
  {
    value: "poll_vote",
    label: t("Poll votes"),
    description: t("Which options someone chose."),
  },
  {
    value: "group",
    label: t("Group changes"),
    description: t("Members, admins, name and settings."),
  },
  {
    value: "call",
    label: t("Calls"),
    description: t("When someone calls, and when it ends."),
  },
  {
    value: "connection",
    label: t("Connection"),
    description: t("A number connects, is logged out or banned."),
  },
  {
    value: "presence",
    label: t("Online status"),
    description: t("When someone you watch comes online or goes offline."),
  },
]

const PRESETS: { label: string; events: WebhookEvent[] }[] = [
  { label: t("Default"), events: ["message", "presence"] },
  { label: t("All"), events: EVENTS.map(({ value }) => value) },
]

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
                key={JSON.stringify({
                  ...state.chatwoot,
                  api_key_set: null,
                  status: null,
                })}
                saved={state.chatwoot}
              />
              <N8nCard
                key={JSON.stringify({ ...state.n8n, api_key_set: null })}
                saved={state.n8n}
              />
              <LinkPreviewCard />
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
  const [events, setEvents] = useState<WebhookEvent[]>(saved.events)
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
                events,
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
            canGenerate
          />
          <FieldSet>
            <FieldLegend variant="label">{t("Events to send")}</FieldLegend>
            <div className="flex flex-wrap gap-2">
              {PRESETS.map((preset) => {
                const chosen =
                  preset.events.length === events.length &&
                  preset.events.every((event) => events.includes(event))
                return (
                  <Button
                    key={preset.label}
                    type="button"
                    size="xs"
                    variant={chosen ? "secondary" : "outline"}
                    aria-pressed={chosen}
                    onClick={() => setEvents(preset.events)}
                  >
                    {preset.label}
                  </Button>
                )
              })}
            </div>
            <div className="grid gap-x-6 gap-y-4 sm:grid-cols-2">
              {EVENTS.map(({ value, label, description }) => {
                const on = events.includes(value)
                return (
                  <Field key={value} orientation="horizontal">
                    <Checkbox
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
                    <FieldContent>
                      <FieldLabel htmlFor={`${id}-${value}`}>
                        {label}
                      </FieldLabel>
                      <FieldDescription>{description}</FieldDescription>
                    </FieldContent>
                  </Field>
                )
              })}
            </div>
          </FieldSet>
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
              <div className="pt-4">
                <WebhookTemplateField
                  events={EVENTS.filter(({ value }) => events.includes(value))}
                  value={template}
                  onChange={setTemplate}
                />
              </div>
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
  const [groups, setGroups] = useState(!saved.skip_groups)
  const [pauseAi, setPauseAi] = useState(saved.pause_ai)
  const save = useSave("Chatwoot")
  const on = saved.url !== ""
  const keySaved = saved.api_key_set && sameUrl(url, saved.url)

  return (
    <IntegrationCard
      title="Chatwoot"
      description={t(
        "Chats appear in your Chatwoot inbox, and what agents answer there goes to WhatsApp."
      )}
      on={on}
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
                skip_groups: !groups,
                pause_ai: pauseAi,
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
            label={t("Access token")}
            description={t(
              "From the profile settings of a Chatwoot user who can open the inbox. The token of an agent bot doesn't work."
            )}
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
            <FieldDescription className="col-span-2">
              {t(
                "The inbox has to be of the type API. Its address in the browser has both numbers: …/accounts/1/settings/inboxes/2."
              )}
            </FieldDescription>
          </div>
          <SwitchField
            label={t("Include groups")}
            description={t("Each group gets one conversation.")}
            checked={groups}
            onChange={setGroups}
          />
          <SwitchField
            label={t("Pause the AI when an agent answers")}
            description={t(
              "It stays out of that chat until the conversation is resolved in Chatwoot."
            )}
            checked={pauseAi}
            onChange={setPauseAi}
          />
          <SaveOrTurnOff
            on={on}
            pending={save.isPending}
            onTurnOff={() => save.mutate({ chatwoot: { url: "" } })}
          />
        </FieldGroup>
      </form>
      {on && <ChatwootConnection saved={saved} />}
    </IntegrationCard>
  )
}

/** What has to be entered in Chatwoot, and whether messages get through. */
function ChatwootConnection({ saved }: { saved: Integrations["chatwoot"] }) {
  const id = useId()
  const { copied, replies, last_webhook_at, last_error, last_error_at } =
    saved.status
  const address = window.location.origin + saved.webhook_path
  const local = /^(localhost|127\.|\[::1\])/.test(window.location.hostname)

  return (
    <div className="mt-6 flex flex-col gap-4 border-t pt-6">
      <Field>
        <FieldLabel htmlFor={id}>{t("Address for answers")}</FieldLabel>
        <div className="flex items-center gap-2">
          <Input
            id={id}
            readOnly
            className="min-w-0 flex-1 font-mono"
            value={address}
            onFocus={(event) => event.target.select()}
          />
          <CopyButton value={address} label={t("Copy address")} />
        </div>
        <FieldDescription>
          {t(
            "Enter it as the webhook URL in the settings of the Chatwoot inbox. Keep it secret: anyone who has it can send messages from your numbers."
          )}
          {local &&
            ` ${t("Chatwoot has to be able to open it. If it runs elsewhere, replace the start with the public address of Relix.")}`}
        </FieldDescription>
      </Field>
      <p className="text-sm text-muted-foreground">
        {t(
          "Since the server started: {copied} copied to Chatwoot, {replies} sent for agents.",
          { copied, replies }
        )}{" "}
        {last_webhook_at
          ? t("Chatwoot last reported at {time}.", {
              time: formatDateTime(last_webhook_at),
            })
          : t("Chatwoot hasn't reported anything yet.")}
      </p>
      {last_error && (
        <Alert variant="destructive">
          <CircleAlertIcon />
          <AlertTitle>{t("The last message didn't get through")}</AlertTitle>
          <AlertDescription className="break-words">
            {translateError(last_error)}
            {last_error_at && ` (${formatDateTime(last_error_at)})`}
          </AlertDescription>
        </Alert>
      )}
    </div>
  )
}

function SwitchField({
  label,
  description,
  checked,
  onChange,
}: {
  label: string
  description: string
  checked: boolean
  onChange: (checked: boolean) => void
}) {
  const id = useId()
  return (
    <Field orientation="horizontal">
      <FieldContent>
        <FieldLabel htmlFor={id}>{label}</FieldLabel>
        <FieldDescription>{description}</FieldDescription>
      </FieldContent>
      <Switch id={id} checked={checked} onCheckedChange={onChange} />
    </Field>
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

function LinkPreviewCard() {
  const id = useId()
  const previews = useQuery({
    queryKey: keys.linkPreviews,
    queryFn: api.linkPreviews,
  })
  const save = useAction(api.setLinkPreviews, {
    success: (state) =>
      state.enabled
        ? t("Link previews turned on")
        : t("Link previews turned off"),
    onSuccess: (state) => queryClient.setQueryData(keys.linkPreviews, state),
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Link previews")}</CardTitle>
        <CardDescription>
          {t("For links in the messages you send, from all your numbers.")}
        </CardDescription>
      </CardHeader>
      <CardContent>
        <QueryState query={previews}>
          {({ enabled }) => (
            <Field orientation="horizontal">
              <FieldContent>
                <FieldLabel htmlFor={id}>
                  {t("Show a preview of the page")}
                </FieldLabel>
                <FieldDescription>
                  {t(
                    "Relix opens the link to get the title and picture, so that site sees the address of this server. Turn it off if you send links that work only once."
                  )}
                </FieldDescription>
              </FieldContent>
              <Switch
                id={id}
                checked={enabled}
                disabled={save.isPending}
                onCheckedChange={(next) => save.mutate(next)}
              />
            </Field>
          )}
        </QueryState>
      </CardContent>
    </Card>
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

/** 32 random bytes in hex. Unlike randomUUID, this also works without HTTPS. */
const randomSecret = () =>
  Array.from(crypto.getRandomValues(new Uint8Array(32)), (byte) =>
    byte.toString(16).padStart(2, "0")
  ).join("")

/** A saved secret can be replaced or removed, but the server never shows it. */
function SecretField({
  label,
  description,
  saved,
  value,
  required,
  onChange,
  onRemove,
  canGenerate = false,
}: {
  label: string
  description: string
  saved: boolean
  value: string
  required?: boolean
  onChange: (value: string) => void
  onRemove?: () => void
  /** For secrets that Relix itself uses, rather than ones from another app. */
  canGenerate?: boolean
}) {
  const id = useId()
  const [generated, setGenerated] = useState<string>()
  // A new secret is readable until it is saved, because the other app needs it too.
  const isGenerated = value !== "" && value === generated
  return (
    <Field>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <div className="flex flex-wrap gap-2">
        <Input
          id={id}
          type={isGenerated ? "text" : "password"}
          className={cn("min-w-40 flex-1", isGenerated && "font-mono")}
          spellCheck={false}
          autoComplete="new-password"
          placeholder={saved ? t("Saved. Type a new one to replace it") : ""}
          value={value}
          required={required}
          onChange={(event) => onChange(event.target.value)}
        />
        {isGenerated && <CopyButton value={value} label={t("Copy secret")} />}
        {canGenerate && (
          <Button
            type="button"
            variant="outline"
            onClick={() => {
              const next = randomSecret()
              setGenerated(next)
              onChange(next)
            }}
          >
            {t("Generate")}
          </Button>
        )}
        {saved && onRemove && (
          <Button type="button" variant="outline" onClick={onRemove}>
            {t("Remove")}
          </Button>
        )}
      </div>
      <FieldDescription>
        {!isGenerated
          ? description
          : saved
            ? t(
                "Copy it to your app, then save. It replaces the current one, and Relix won't show it again."
              )
            : t("Copy it to your app, then save. Relix won't show it again.")}
      </FieldDescription>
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
