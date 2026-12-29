import { CircleAlertIcon } from "lucide-react"
import { useRouteError } from "react-router"

import { EmptyState } from "@/components/query-state"
import { Button } from "@/components/ui/button"

export function RouteError() {
  const error = useRouteError()

  return (
    <div className="grid min-h-svh place-items-center p-4">
      <EmptyState
        icon={CircleAlertIcon}
        title="This page crashed"
        description={error instanceof Error ? error.message : "Unknown error"}
      >
        <Button onClick={() => window.location.reload()}>Reload</Button>
      </EmptyState>
    </div>
  )
}
