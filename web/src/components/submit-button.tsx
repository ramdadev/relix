import type { LucideIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { Spinner } from "@/components/ui/spinner"

export function SubmitButton({
  pending,
  disabled,
  icon: Icon,
  type = "submit",
  children,
  ...props
}: React.ComponentProps<typeof Button> & {
  pending: boolean
  icon?: LucideIcon
}) {
  return (
    <Button type={type} disabled={disabled || pending} {...props}>
      {pending ? (
        <Spinner data-icon="inline-start" />
      ) : (
        Icon && <Icon data-icon="inline-start" />
      )}
      {children}
    </Button>
  )
}
