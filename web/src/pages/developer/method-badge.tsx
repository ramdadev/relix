import { Badge } from "@/components/ui/badge"
import type { Endpoint } from "@/lib/openapi"

const VARIANTS = {
  GET: "info",
  POST: "success",
  PUT: "warning",
  DELETE: "destructive",
} as const

export function MethodBadge({ endpoint }: { endpoint: Endpoint }) {
  return (
    <Badge
      variant={endpoint.isWebSocket ? "secondary" : VARIANTS[endpoint.method]}
      className="w-15 font-mono text-[0.6875rem]"
    >
      {endpoint.isWebSocket ? "WS" : endpoint.method}
    </Badge>
  )
}
