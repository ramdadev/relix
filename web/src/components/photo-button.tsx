import { ImageUpIcon } from "lucide-react"

import { useFileDialog } from "@/components/file-field"
import { SubmitButton } from "@/components/submit-button"
import { t } from "@/i18n"

export function PhotoButton({
  pending,
  disabled,
  onPick,
  children,
}: {
  pending: boolean
  disabled?: boolean
  onPick: (file: File) => void
  children: React.ReactNode
}) {
  const dialog = useFileDialog({
    accept: "image/*",
    label: t("Choose a photo"),
    onPick,
  })

  return (
    <>
      {dialog.input}
      <SubmitButton
        type="button"
        variant="outline"
        icon={ImageUpIcon}
        pending={pending}
        disabled={disabled}
        onClick={dialog.open}
      >
        {children}
      </SubmitButton>
    </>
  )
}
