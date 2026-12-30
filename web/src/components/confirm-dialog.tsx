import { useState } from "react"

import { SubmitButton } from "@/components/submit-button"
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog"
import { t } from "@/i18n"

type ConfirmDialogProps = {
  title: string
  description: string
  action: string
  /** The dialog stays open if this rejects. */
  onConfirm: () => Promise<unknown>
  variant?: "destructive" | "default"
  trigger?: React.ReactElement
  open?: boolean
  onOpenChange?: (open: boolean) => void
}

export function ConfirmDialog({
  title,
  description,
  action,
  onConfirm,
  variant = "destructive",
  trigger,
  open,
  onOpenChange,
}: ConfirmDialogProps) {
  const [innerOpen, setInnerOpen] = useState(false)
  const [pending, setPending] = useState(false)
  const setOpen = onOpenChange ?? setInnerOpen

  async function confirm() {
    setPending(true)
    try {
      await onConfirm()
      setOpen(false)
    } catch {
      // useAction already showed the error.
    } finally {
      setPending(false)
    }
  }

  return (
    <AlertDialog open={open ?? innerOpen} onOpenChange={setOpen}>
      {trigger && <AlertDialogTrigger render={trigger} />}
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
          <AlertDialogDescription>{description}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={pending}>
            {t("Cancel")}
          </AlertDialogCancel>
          <SubmitButton
            type="button"
            variant={variant}
            pending={pending}
            onClick={confirm}
          >
            {action}
          </SubmitButton>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
