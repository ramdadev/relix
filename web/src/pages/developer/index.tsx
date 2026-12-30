import { ArrowLeftIcon, ExternalLinkIcon } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import { Link, useSearchParams } from "react-router"

import { Page } from "@/components/page"
import { QueryState } from "@/components/query-state"
import { Button } from "@/components/ui/button"
import { t } from "@/i18n"
import { rememberDeviceId } from "@/lib/current-device"
import { useCurrentPlace } from "@/lib/navigation"
import { groupEndpoints, type Endpoint, type OpenApiSpec } from "@/lib/openapi"
import { useDevice, useOpenApi } from "@/lib/queries"
import { cn } from "@/lib/utils"
import { EndpointList } from "@/pages/developer/endpoint-list"
import { LiveEvents } from "@/pages/developer/live-events"
import { Playground } from "@/pages/developer/playground"

export default function DeveloperPage() {
  const spec = useOpenApi()
  return (
    <Page
      title={t("API playground")}
      description={t(
        "Try every endpoint, see what it returns, and copy the code."
      )}
      actions={
        <Button
          variant="outline"
          className="bg-card"
          nativeButton={false}
          render={<a href="/docs" target="_blank" rel="noreferrer" />}
        >
          Swagger UI
          <ExternalLinkIcon data-icon="inline-end" />
        </Button>
      }
    >
      <QueryState query={spec} rows={6}>
        {(data) => <Explorer spec={data} />}
      </QueryState>
    </Page>
  )
}

function Explorer({ spec }: { spec: OpenApiSpec }) {
  const [params] = useSearchParams()
  const { deviceId } = useCurrentPlace()
  const device = useDevice(deviceId ?? "")

  useEffect(() => {
    if (deviceId) rememberDeviceId(deviceId)
  }, [deviceId])

  // Kept while switching endpoints, and never written to the browser's storage.
  const [apiKey, setApiKey] = useState("")

  const groups = groupEndpoints(spec)
  const all = groups.flatMap((group) => group.endpoints)
  const picked = all.find(({ id }) => id === params.get("endpoint"))
  const endpoint =
    picked ?? all.find(({ path }) => path === "/api/devices") ?? all[0]

  const linkTo = (target?: Endpoint) => {
    const next = new URLSearchParams(params)
    if (target) next.set("endpoint", target.id)
    else next.delete("endpoint")
    return `?${next}`
  }

  return (
    <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-[20rem_minmax(0,1fr)]">
      {/* Small screens show the list or the endpoint, not both. */}
      <EndpointList
        groups={groups}
        selected={endpoint}
        linkTo={linkTo}
        className={cn(picked && "max-lg:hidden")}
      />
      <div
        className={cn(
          "@container flex min-w-0 flex-col gap-4",
          !picked && "max-lg:hidden"
        )}
      >
        <EndpointHeading
          key={`heading ${endpoint.id}`}
          endpoint={endpoint}
          backTo={linkTo()}
        />
        {endpoint.isWebSocket ? (
          <LiveEvents />
        ) : (
          <Playground
            key={endpoint.id}
            endpoint={endpoint}
            device={device}
            apiKey={apiKey}
            onApiKeyChange={setApiKey}
          />
        )}
      </div>
    </div>
  )
}

function EndpointHeading({
  endpoint,
  backTo,
}: {
  endpoint: Endpoint
  backTo: string
}) {
  const ref = useRef<HTMLDivElement>(null)

  useEffect(() => {
    ref.current
      ?.closest("[data-slot=scroll-area-viewport]")
      ?.scrollTo({ top: 0 })
  }, [])

  return (
    <div ref={ref} className="flex flex-col items-start gap-1">
      <Button
        variant="ghost"
        size="sm"
        className="-ml-2 lg:hidden"
        nativeButton={false}
        render={<Link to={backTo} />}
      >
        <ArrowLeftIcon data-icon="inline-start" />
        {t("All endpoints")}
      </Button>
      <h2 className="font-heading text-lg font-semibold text-balance">
        {endpoint.summary}
      </h2>
      {endpoint.description && (
        <div className="text-sm text-muted-foreground">
          {endpoint.description.replaceAll("`", "")}
        </div>
      )}
    </div>
  )
}
