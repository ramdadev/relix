import { CircleAlertIcon } from "lucide-react"
import { useRouteError } from "react-router"

import { EmptyState } from "@/components/query-state"
import { Button } from "@/components/ui/button"
import { t } from "@/i18n"

export function RouteError() {
  const error = useRouteError()

  return (
    <div className="grid min-h-svh place-items-center p-4">
      <EmptyState
        icon={CircleAlertIcon}
        title={t("This page crashed")}
        description={
          error instanceof Error ? error.message : t("Unknown error")
        }
      >
        <Button onClick={() => window.location.reload()}>{t("Reload")}</Button>
      </EmptyState>
    </div>
  )
}
