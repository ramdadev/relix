import { CompassIcon } from "lucide-react"
import { Link } from "react-router"

import { EmptyState } from "@/components/query-state"
import { Button } from "@/components/ui/button"
import { t } from "@/i18n"

export function NotFoundPage() {
  return (
    <EmptyState
      icon={CompassIcon}
      title={t("Page not found")}
      description={t("The link may be old, or the address may have a typo.")}
    >
      <Button render={<Link to="/" />} nativeButton={false}>
        {t("Go to overview")}
      </Button>
    </EmptyState>
  )
}
