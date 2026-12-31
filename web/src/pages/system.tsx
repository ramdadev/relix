import { useQuery, useQueryClient } from "@tanstack/react-query"
import {
  BotIcon,
  CircleAlertIcon,
  CircleCheckIcon,
  CircleOffIcon,
  ClockIcon,
  DatabaseIcon,
  DownloadIcon,
  ExternalLinkIcon,
  MessagesSquareIcon,
  RefreshCwIcon,
  SmartphoneIcon,
  TriangleAlertIcon,
  WebhookIcon,
  WorkflowIcon,
} from "lucide-react"
import { useState } from "react"
import { Link } from "react-router"

import { ConfirmDialog } from "@/components/confirm-dialog"
import { DeviceAvatar } from "@/components/device-avatar"
import { IconTile } from "@/components/icon-tile"
import { Page } from "@/components/page"
import { EmptyState, QueryState } from "@/components/query-state"
import { SubmitButton } from "@/components/submit-button"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Badge } from "@/components/ui/badge"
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
  FieldLabel,
} from "@/components/ui/field"
import {
  Item,
  ItemActions,
  ItemContent,
  ItemDescription,
  ItemGroup,
  ItemMedia,
  ItemTitle,
} from "@/components/ui/item"
import { Switch } from "@/components/ui/switch"
import { t, translateError } from "@/i18n"
import { api } from "@/lib/api"
import {
  deviceName,
  formatBytes,
  formatDateTime,
  formatNumber,
} from "@/lib/format"
import { keys, useAction, useUpdates } from "@/lib/queries"
import type {
  Health,
  HealthStatus,
  NumberHealth,
  ServiceHealth,
} from "@/lib/types"

const STATUS = {
  ok: { variant: "success", icon: CircleCheckIcon, label: t("Good") },
  warning: {
    variant: "warning",
    icon: TriangleAlertIcon,
    label: t("Needs attention"),
  },
  error: {
    variant: "destructive",
    icon: CircleAlertIcon,
    label: t("Problem"),
  },
  off: { variant: "outline", icon: CircleOffIcon, label: t("Not in use") },
} as const

const CONNECTION = {
  connected: t("Connected"),
  disconnected: t("Offline"),
  logged_out: t("Logged out on the phone"),
  banned: t("Banned by WhatsApp"),
}

export default function SystemPage() {
  const health = useQuery({
    queryKey: keys.health,
    queryFn: api.health,
    staleTime: 0,
    refetchInterval: 10_000,
    refetchOnWindowFocus: true,
    retry: false,
  })

  return (
    <Page
      title={t("Server health")}
      description={t("Checked again every 10 seconds while this page is open.")}
      actions={
        <SubmitButton
          type="button"
          variant="outline"
          icon={RefreshCwIcon}
          pending={health.isFetching}
          onClick={() => health.refetch()}
        >
          {t("Check now")}
        </SubmitButton>
      }
    >
      <QueryState query={health}>
        {(data) => (
          <>
            {health.isError ? (
              <Alert variant="destructive">
                <CircleAlertIcon />
                <AlertTitle>{health.error.message}</AlertTitle>
                <AlertDescription>
                  {t("What you see below is from {time}.", {
                    time: formatDateTime(
                      new Date(health.dataUpdatedAt).toISOString()
                    ),
                  })}
                </AlertDescription>
              </Alert>
            ) : (
              <Verdict health={data} />
            )}
            <NewVersion />
            <Facts health={data} />
            <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-2">
              <Numbers numbers={data.numbers} />
              <Services health={data} />
            </div>
            <UpdateSettings />
          </>
        )}
      </QueryState>
    </Page>
  )
}

function Verdict({ health: { status } }: { health: Health }) {
  const { icon: Icon } = STATUS[status]
  const text = {
    ok: t("Everything works"),
    off: t("Everything works"),
    warning: t("Relix works, but something needs attention"),
    error: t("Something doesn't work"),
  }[status]
  return (
    <Alert variant={status === "error" ? "destructive" : "default"}>
      <Icon />
      <AlertTitle>{text}</AlertTitle>
      {status !== "ok" && (
        <AlertDescription>{t("The details are below.")}</AlertDescription>
      )}
    </Alert>
  )
}

function NewVersion() {
  const { data: updates } = useUpdates()
  const [confirming, setConfirming] = useState(false)
  const install = useAction(async (version: string) => {
    await api.installUpdate(version)
    await api.untilRestarted()
    window.location.reload()
  })
  if (!updates?.available || !updates.latest) return null
  const { latest, current, install_problem, install_failed } = updates
  const installing = install.isPending || install.isSuccess
  return (
    <Item variant="outline" className="bg-card">
      <ItemMedia>
        <IconTile icon={DownloadIcon} />
      </ItemMedia>
      <ItemContent className="min-w-60">
        <ItemTitle>
          {t("Relix {version} is available", { version: latest })}
        </ItemTitle>
        <ItemDescription className="line-clamp-none">
          {installing
            ? t("Installing. This page reloads when it is done.")
            : t("You are using {version}.", { version: current })}{" "}
          {!installing && install_problem && translateError(install_problem)}
        </ItemDescription>
        {!installing && install_failed && (
          <p className="text-sm wrap-anywhere text-destructive">
            {t("The last update didn't start, so Relix went back: {reason}", {
              reason: install_failed,
            })}
          </p>
        )}
      </ItemContent>
      <ItemActions className="flex-wrap">
        <Button
          size="sm"
          variant="outline"
          nativeButton={false}
          render={<a href={updates.url} target="_blank" rel="noreferrer" />}
        >
          {t("What's new")}
          <ExternalLinkIcon data-icon="inline-end" />
        </Button>
        {!install_problem && (
          <SubmitButton
            type="button"
            size="sm"
            icon={DownloadIcon}
            pending={installing}
            onClick={() => setConfirming(true)}
          >
            {t("Update now")}
          </SubmitButton>
        )}
      </ItemActions>
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        variant="default"
        title={t("Update to Relix {version}?", { version: latest })}
        description={t(
          "Relix downloads it from GitHub, checks it and restarts, which takes a few seconds. Your numbers stay linked. You then have to sign in again."
        )}
        action={t("Update and restart")}
        onConfirm={async () => install.mutate(latest)}
      />
    </Item>
  )
}

function UpdateSettings() {
  const client = useQueryClient()
  const { data: updates } = useUpdates()
  const change = useAction(api.setUpdates, {
    onSuccess: (saved) => client.setQueryData(keys.updates, saved),
  })
  const check = useAction(() => api.checkUpdates(), {
    success: ({ available, latest = "" }) =>
      available
        ? t("Version {latest} is available", { latest })
        : t("You have the latest version"),
    onSuccess: (found) => client.setQueryData(keys.updates, found),
  })
  if (!updates) return null
  return (
    <Card size="sm">
      <CardContent>
        <Field orientation="horizontal">
          <FieldContent>
            <FieldLabel htmlFor="check-updates">
              {t("Tell me about new versions")}
            </FieldLabel>
            <FieldDescription>
              {updates.supported
                ? t(
                    "Relix asks GitHub once a day. It sends nothing about your numbers or messages."
                  )
                : t(
                    "This build has no version number, so Relix can't compare it with the releases on GitHub."
                  )}
              {updates.checked_at &&
                ` ${t("Last checked {time}.", { time: formatDateTime(updates.checked_at) })}`}
            </FieldDescription>
          </FieldContent>
          <Switch
            id="check-updates"
            checked={
              updates.supported &&
              (change.isPending ? change.variables : updates.enabled)
            }
            disabled={!updates.supported || change.isPending}
            onCheckedChange={(enabled) => change.mutate(enabled)}
          />
        </Field>
        <SubmitButton
          type="button"
          variant="outline"
          size="sm"
          className="mt-3"
          icon={RefreshCwIcon}
          pending={check.isPending}
          disabled={!updates.supported || change.isPending}
          onClick={() => check.mutate()}
        >
          {t("Check for updates")}
        </SubmitButton>
      </CardContent>
    </Card>
  )
}

function uptime(startedAt: string) {
  const minutes = Math.max(
    Math.floor((Date.now() - Date.parse(startedAt)) / 60_000),
    0
  )
  if (minutes < 60) return t("{count} minutes", { count: minutes })
  const hours = Math.floor(minutes / 60)
  if (hours < 48) return t("{count} hours", { count: hours })
  return t("{count} days", { count: Math.floor(hours / 24) })
}

function Facts({ health }: { health: Health }) {
  const { database, version, started_at, memory, memory_of } = health
  const facts = [
    { label: t("Running for"), value: uptime(started_at) },
    { label: t("Version"), value: version },
    {
      label: memory_of === "process" ? t("Memory") : t("Memory for data"),
      value: formatBytes(memory),
    },
    database.disk_free === undefined
      ? {
          label: t("Database size"),
          value: database.size ? formatBytes(database.size) : "—",
        }
      : { label: t("Free disk space"), value: formatBytes(database.disk_free) },
  ]
  return (
    <Card size="sm">
      <CardContent>
        <dl className="grid grid-cols-2 gap-4 lg:grid-cols-4">
          {facts.map(({ label, value }) => (
            <div key={label} className="flex min-w-0 flex-col gap-0.5">
              <dt className="text-sm text-muted-foreground">{label}</dt>
              <dd className="truncate text-xl font-semibold">{value}</dd>
            </div>
          ))}
        </dl>
      </CardContent>
    </Card>
  )
}

function StatusBadge({ status }: { status: HealthStatus }) {
  const { variant, icon: Icon, label } = STATUS[status]
  return (
    <Badge variant={variant}>
      <Icon data-icon="inline-start" />
      {label}
    </Badge>
  )
}

function Numbers({ numbers }: { numbers: NumberHealth[] }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("WhatsApp numbers")}</CardTitle>
        <CardDescription>
          {t("Relix reconnects by itself when the connection drops.")}
        </CardDescription>
      </CardHeader>
      <CardContent>
        {numbers.length === 0 ? (
          <EmptyState
            icon={SmartphoneIcon}
            title={t("No numbers yet")}
            description={t(
              "Link a WhatsApp account to start sending messages."
            )}
          />
        ) : (
          <ItemGroup className="has-data-[size=sm]:gap-1">
            {numbers.map((number) => {
              const name = deviceName({ label: number.label, phone: number.id })
              return (
                <Item key={number.id} size="sm" render={<Link to="/devices" />}>
                  <ItemMedia>
                    <DeviceAvatar
                      device={{
                        id: number.id,
                        label: number.label,
                        phone: number.id,
                        connected: number.connection === "connected",
                      }}
                    />
                  </ItemMedia>
                  <ItemContent>
                    <ItemTitle className="tabular-nums">{name}</ItemTitle>
                    <ItemDescription className="line-clamp-none">
                      {numberDetails(number)}
                    </ItemDescription>
                  </ItemContent>
                  <ItemActions>
                    <StatusBadge status={number.status} />
                  </ItemActions>
                </Item>
              )
            })}
          </ItemGroup>
        )}
      </CardContent>
    </Card>
  )
}

function numberDetails({ connection, since, reason, drops }: NumberHealth) {
  const state = CONNECTION[connection]
  return [
    since
      ? t("{state} since {time}", { state, time: formatDateTime(since) })
      : state,
    reason,
    drops > 0 && t("connection lost {count} times", { count: drops }),
  ]
    .filter(Boolean)
    .join(" · ")
}

function serviceDetails(service: ServiceHealth, done: string) {
  if (service.status === "off") return t("Not set up.")
  if (service.last_error) {
    const error = translateError(service.last_error)
    return service.last_error_at
      ? `${error} (${formatDateTime(service.last_error_at)})`
      : error
  }
  if (service.done === 0)
    return t("Nothing to do yet since the server started.")
  return done
}

function Services({ health }: { health: Health }) {
  const { database, outbox, webhook, chatwoot, n8n, ai } = health
  const services = [
    {
      name: t("Database"),
      icon: DatabaseIcon,
      status: database.status,
      details: databaseDetails(database),
    },
    {
      name: t("Outgoing messages"),
      icon: ClockIcon,
      status: outbox.status,
      details: outboxDetails(outbox),
    },
    {
      name: "Webhook",
      icon: WebhookIcon,
      status: webhook.status,
      details: serviceDetails(
        webhook,
        t("{count} requests delivered.", { count: webhook.done })
      ),
      to: "/integrations",
    },
    {
      name: "Chatwoot",
      icon: MessagesSquareIcon,
      status: chatwoot.status,
      details: serviceDetails(
        chatwoot,
        t("{count} messages passed on.", { count: chatwoot.done })
      ),
      to: "/integrations",
    },
    {
      name: "n8n",
      icon: WorkflowIcon,
      status: n8n.status,
      details: serviceDetails(
        n8n,
        t("{count} messages passed on.", { count: n8n.done })
      ),
      to: "/integrations",
    },
    {
      name: t("AI auto-reply"),
      icon: BotIcon,
      status: ai.status,
      details: serviceDetails(
        ai,
        t("{count} replies since the server started.", { count: ai.done })
      ),
      to: "/ai",
    },
  ]
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Services")}</CardTitle>
        <CardDescription>
          {t("What Relix needs, and what it passes messages on to.")}
        </CardDescription>
      </CardHeader>
      <CardContent>
        <ItemGroup className="has-data-[size=sm]:gap-1">
          {services.map(({ name, icon, status, details, to }) => (
            <Item
              key={name}
              size="sm"
              render={to ? <Link to={to} /> : undefined}
            >
              <ItemMedia>
                <IconTile icon={icon} />
              </ItemMedia>
              <ItemContent>
                <ItemTitle>{name}</ItemTitle>
                <ItemDescription className="line-clamp-none wrap-anywhere">
                  {details}
                </ItemDescription>
              </ItemContent>
              <ItemActions>
                <StatusBadge status={status} />
              </ItemActions>
            </Item>
          ))}
        </ItemGroup>
      </CardContent>
    </Card>
  )
}

function databaseDetails(database: Health["database"]) {
  if (database.error) return translateError(database.error)
  const parts = [
    t("{type}, answers in {ms} ms", {
      type: database.type === "postgres" ? "PostgreSQL" : "SQLite",
      ms:
        database.latency_ms < 1
          ? "< 1"
          : formatNumber(Math.round(database.latency_ms)),
    }),
  ]
  if (database.size) parts.push(formatBytes(database.size))
  // Only a full disk or a slow answer can cause this without an error.
  if (database.status !== "ok" && database.latency_ms < 1000)
    parts.push(t("the disk is almost full"))
  return parts.join(" · ")
}

function outboxDetails(outbox: Health["outbox"]) {
  const parts = [
    outbox.queue_failed > 0 &&
      t("{count} in the queue failed in the last 24 hours", {
        count: outbox.queue_failed,
      }),
    outbox.scheduled_failed > 0 &&
      t("{count} scheduled ones failed or were missed in the last 24 hours", {
        count: outbox.scheduled_failed,
      }),
    outbox.scheduled_overdue > 0 &&
      t("{count} scheduled messages are late", {
        count: outbox.scheduled_overdue,
      }),
    outbox.broadcasts_paused > 0 &&
      t("{count} broadcasts were paused because of a problem", {
        count: outbox.broadcasts_paused,
      }),
    outbox.queued > 0 &&
      t("{count} waiting in the queue", { count: outbox.queued }),
    outbox.broadcasts > 0 &&
      t("{count} broadcasts running", { count: outbox.broadcasts }),
  ].filter(Boolean)
  return parts.join(" · ") || t("Nothing is waiting.")
}
