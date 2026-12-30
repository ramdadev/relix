import {
  ListChecksIcon,
  MegaphoneIcon,
  MinusIcon,
  PlusIcon,
} from "lucide-react"
import { useId, useState } from "react"

import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupInput,
} from "@/components/ui/input-group"
import { ConfirmDialog } from "@/components/confirm-dialog"
import { Page } from "@/components/page"
import { PhoneListField } from "@/components/phone-list-field"
import { EmptyState } from "@/components/query-state"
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
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { Textarea } from "@/components/ui/textarea"
import { t, translateError } from "@/i18n"
import { useDeviceId } from "@/lib/current-device"
import { formatPhone, parsePhoneList } from "@/lib/format"
import { useAction, useDeviceApi } from "@/lib/queries"
import type { BlastResult } from "@/lib/types"

function formatDuration(seconds: number) {
  if (seconds < 60) {
    const rounded = Math.max(Math.ceil(seconds), 1)
    return t("{count} seconds", { count: rounded })
  }
  const minutes = Math.ceil(seconds / 60)
  return t("{count} minutes", { count: minutes })
}

export default function BroadcastPage() {
  const id = useId()
  const device = useDeviceApi(useDeviceId())
  const [recipients, setRecipients] = useState("")
  const [message, setMessage] = useState("")
  const [delay, setDelay] = useState("3")
  const [results, setResults] = useState<BlastResult[]>()

  const { valid, invalid } = parsePhoneList(recipients)
  const seconds = Number(delay)
  const ready =
    valid.length > 0 &&
    invalid.length === 0 &&
    message.trim() !== "" &&
    seconds >= 0

  const blast = useAction(
    () =>
      device.blast({
        phones: valid,
        message: message.trim(),
        delay_ms: Math.round(seconds * 1000),
      }),
    { onSuccess: (data) => setResults(data.results) }
  )

  const duration = formatDuration(Math.max(valid.length - 1, 0) * seconds)

  return (
    <Page
      title={t("Broadcast")}
      description={t("Send the same text to many people, one after another.")}
    >
      <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>{t("Message")}</CardTitle>
            <CardDescription>
              {t("Everyone gets the same text.")}
            </CardDescription>
          </CardHeader>
          <CardContent>
            <FieldGroup>
              <PhoneListField
                label={t("Recipients")}
                value={recipients}
                onChange={setRecipients}
              />
              <Field>
                <FieldLabel htmlFor={`${id}-message`}>
                  {t("Message")}
                </FieldLabel>
                <Textarea
                  id={`${id}-message`}
                  rows={5}
                  className="max-h-80"
                  value={message}
                  onChange={(event) => setMessage(event.target.value)}
                />
              </Field>
              <Field>
                <FieldLabel htmlFor={`${id}-delay`}>
                  {t("Seconds between messages")}
                </FieldLabel>
                <InputGroup className="max-w-36">
                  <InputGroupInput
                    id={`${id}-delay`}
                    inputMode="decimal"
                    value={delay}
                    onChange={(event) =>
                      setDelay(event.target.value.replace(",", "."))
                    }
                  />
                  <InputGroupAddon align="inline-end">
                    <InputGroupButton
                      size="icon-xs"
                      aria-label={t("One second less")}
                      disabled={!(seconds >= 1)}
                      onClick={() => setDelay(String(seconds - 1))}
                    >
                      <MinusIcon />
                    </InputGroupButton>
                    <InputGroupButton
                      size="icon-xs"
                      aria-label={t("One second more")}
                      disabled={!(seconds >= 0)}
                      onClick={() => setDelay(String(seconds + 1))}
                    >
                      <PlusIcon />
                    </InputGroupButton>
                  </InputGroupAddon>
                </InputGroup>
                <FieldDescription>
                  {t(
                    "WhatsApp can ban numbers that send many messages quickly."
                  )}
                </FieldDescription>
              </Field>
              <ConfirmDialog
                trigger={
                  <Button className="self-start" disabled={!ready}>
                    <MegaphoneIcon data-icon="inline-start" />
                    {t("Send broadcast")}
                  </Button>
                }
                title={t("Send to {count} people?", { count: valid.length })}
                description={t(
                  "This takes about {duration}. Keep this page open: closing it stops the broadcast.",
                  { duration }
                )}
                action={t("Send")}
                onConfirm={() => {
                  setResults(undefined)
                  return blast.mutateAsync()
                }}
              />
            </FieldGroup>
          </CardContent>
        </Card>
        <Results results={results} />
      </div>
    </Page>
  )
}

function Results({ results }: { results?: BlastResult[] }) {
  const sent = results?.filter((result) => result.success).length

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Results")}</CardTitle>
        <CardDescription>
          {results
            ? t("{sent} of {total} sent", {
                sent: sent ?? 0,
                total: results.length,
              })
            : t("What happened to each message.")}
        </CardDescription>
      </CardHeader>
      <CardContent>
        {results ? (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("Number")}</TableHead>
                <TableHead>{t("Result")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {results.map((result) => (
                <TableRow key={result.phone}>
                  <TableCell className="tabular-nums">
                    {formatPhone(result.phone)}
                  </TableCell>
                  <TableCell className="whitespace-normal">
                    {result.success ? (
                      <Badge variant="success">{t("Sent")}</Badge>
                    ) : (
                      <span className="text-destructive">
                        {result.error && translateError(result.error)}
                      </span>
                    )}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        ) : (
          <EmptyState
            icon={ListChecksIcon}
            title={t("No broadcast yet")}
            description={t(
              "Results appear here once every message has been tried."
            )}
          />
        )}
      </CardContent>
    </Card>
  )
}
