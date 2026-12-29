import { CompassIcon } from "lucide-react"
import { Link } from "react-router"

import { EmptyState } from "@/components/query-state"
import { Button } from "@/components/ui/button"

export function NotFoundPage() {
  return (
    <EmptyState
      icon={CompassIcon}
      title="Page not found"
      description="The link may be old, or the address may have a typo."
    >
      <Button render={<Link to="/" />} nativeButton={false}>
        Go to overview
      </Button>
    </EmptyState>
  )
}
