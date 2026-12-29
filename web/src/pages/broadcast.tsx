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
import { useDeviceId } from "@/lib/current-device"
import { formatPhone, parsePhoneList } from "@/lib/format"
import { useAction, useDeviceApi } from "@/lib/queries"
import type { BlastResult } from "@/lib/types"

function formatDuration(seconds: number) {
  if (seconds < 60) {
    const rounded = Math.max(Math.ceil(seconds), 1)
    return `${rounded} ${rounded === 1 ? "second" : "seconds"}`
  }
  const minutes = Math.ceil(seconds / 60)
  return `${minutes} ${minutes === 1 ? "minute" : "minutes"}`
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

  const people = `${valid.length} ${valid.length === 1 ? "person" : "people"}`
  const duration = formatDuration(Math.max(valid.length - 1, 0) * seconds)

  return (
    <Page
      title="Broadcast"
      description="Send the same text to many people, one after another."
    >
      <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>Message</CardTitle>
            <CardDescription>Everyone gets the same text.</CardDescription>
          </CardHeader>
          <CardContent>
            <FieldGroup>
              <PhoneListField
                label="Recipients"
                value={recipients}
                onChange={setRecipients}
              />
              <Field>
                <FieldLabel htmlFor={`${id}-message`}>Message</FieldLabel>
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
                  Seconds between messages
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
                      aria-label="One second less"
                      disabled={!(seconds >= 1)}
                      onClick={() => setDelay(String(seconds - 1))}
                    >
                      <MinusIcon />
                    </InputGroupButton>
                    <InputGroupButton
                      size="icon-xs"
                      aria-label="One second more"
                      disabled={!(seconds >= 0)}
                      onClick={() => setDelay(String(seconds + 1))}
                    >
                      <PlusIcon />
                    </InputGroupButton>
                  </InputGroupAddon>
                </InputGroup>
                <FieldDescription>
                  WhatsApp can ban numbers that send many messages quickly.
                </FieldDescription>
              </Field>
              <ConfirmDialog
                trigger={
                  <Button className="self-start" disabled={!ready}>
                    <MegaphoneIcon data-icon="inline-start" />
                    Send broadcast
                  </Button>
                }
                title={`Send to ${people}?`}
                description={`This takes about ${duration}. Keep this page open: closing it stops the broadcast.`}
                action="Send"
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
        <CardTitle>Results</CardTitle>
        <CardDescription>
          {results
            ? `${sent} of ${results.length} sent`
            : "What happened to each message."}
        </CardDescription>
      </CardHeader>
      <CardContent>
        {results ? (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Number</TableHead>
                <TableHead>Result</TableHead>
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
                      <Badge variant="success">Sent</Badge>
                    ) : (
                      <span className="text-destructive">{result.error}</span>
                    )}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        ) : (
          <EmptyState
            icon={ListChecksIcon}
            title="No broadcast yet"
            description="Results appear here once every message has been tried."
          />
        )}
      </CardContent>
    </Card>
  )
}
