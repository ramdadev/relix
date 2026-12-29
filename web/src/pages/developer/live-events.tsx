import { PlugIcon, RadioIcon, Trash2Icon, UnplugIcon } from "lucide-react"
import { useEffect, useState } from "react"

import { CodeBlock } from "@/components/code-block"
import { EmptyState } from "@/components/query-state"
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
import { webSocketSample } from "@/lib/code-samples"
import { liveUrl } from "@/lib/live"

const MAX_EVENTS = 100

type Status = "off" | "connecting" | "open" | "closed"

const STATUS = {
  off: { variant: "outline", label: "Not connected" },
  connecting: { variant: "warning", label: "Connecting" },
  open: { variant: "success", label: "Connected" },
  closed: { variant: "destructive", label: "Connection closed" },
} as const

/** Shows what /ws sends, exactly as an app would receive it. */
export function LiveEvents() {
  const [socket, setSocket] = useState<WebSocket>()
  const [status, setStatus] = useState<Status>("off")
  const [events, setEvents] = useState<string[]>([])

  useEffect(() => () => socket?.close(), [socket])

  function connect() {
    const next = new WebSocket(liveUrl(), "relix")
    next.onopen = () => setStatus("open")
    next.onclose = () => {
      setStatus((current) => (current === "off" ? "off" : "closed"))
      setSocket(undefined)
    }
    next.onmessage = ({ data }) => {
      const event = JSON.stringify(JSON.parse(data), null, 2)
      setEvents((current) => [event, ...current].slice(0, MAX_EVENTS))
    }
    setStatus("connecting")
    setSocket(next)
  }

  function disconnect() {
    setStatus("off")
    socket?.close()
  }

  const { variant, label } = STATUS[status]
  return (
    <div className="grid grid-cols-1 items-start gap-4 @3xl:grid-cols-2">
      <Card>
        <CardHeader>
          <CardTitle>Events</CardTitle>
          <CardDescription>
            Newest first, from every linked number.
          </CardDescription>
          <CardAction>
            <Badge variant={variant}>{label}</Badge>
          </CardAction>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          <div className="flex flex-wrap gap-2">
            {socket ? (
              <Button variant="outline" onClick={disconnect}>
                <UnplugIcon data-icon="inline-start" />
                Disconnect
              </Button>
            ) : (
              <Button onClick={connect}>
                <PlugIcon data-icon="inline-start" />
                Connect
              </Button>
            )}
            {events.length > 0 && (
              <Button variant="ghost" onClick={() => setEvents([])}>
                <Trash2Icon data-icon="inline-start" />
                Clear
              </Button>
            )}
          </div>
          {events.length > 0 ? (
            <CodeBlock json label="events" code={events.join("\n\n")} />
          ) : (
            <EmptyState
              icon={RadioIcon}
              title={status === "open" ? "Waiting for events" : "No events yet"}
              description={
                status === "open"
                  ? "Send a message to one of your numbers to see it here."
                  : "Connect to see messages as they arrive."
              }
            />
          )}
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle>Code</CardTitle>
          <CardDescription>Connect from your own app.</CardDescription>
        </CardHeader>
        <CardContent>
          <CodeBlock label="code" code={webSocketSample(liveUrl())} />
        </CardContent>
      </Card>
    </div>
  )
}
