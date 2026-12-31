import { FileIcon, UploadIcon, XIcon } from "lucide-react"
import { useRef } from "react"

import {
  Attachment,
  AttachmentAction,
  AttachmentActions,
  AttachmentContent,
  AttachmentDescription,
  AttachmentMedia,
  AttachmentTitle,
  AttachmentTrigger,
} from "@/components/ui/attachment"
import { Input } from "@/components/ui/input"
import { t } from "@/i18n"
import { formatBytes } from "@/lib/format"

/** The browser's file dialog without its own button: call `open` from any component. */
export function useFileDialog({
  accept,
  multiple,
  label,
  onPick,
}: {
  accept?: string
  multiple?: boolean
  label: string
  onPick: (file: File, all: File[]) => void
}) {
  const ref = useRef<HTMLInputElement>(null)
  return {
    open: () => ref.current?.click(),
    input: (
      <Input
        ref={ref}
        type="file"
        accept={accept}
        multiple={multiple}
        aria-label={label}
        className="hidden"
        onChange={(event) => {
          const files = [...(event.target.files ?? [])]
          if (files.length) onPick(files[0], files)
          event.target.value = ""
        }}
      />
    ),
  }
}

export function FileField({
  file,
  accept,
  invalid,
  onChange,
}: {
  file?: File
  accept?: string
  invalid?: boolean
  onChange: (file: File | undefined) => void
}) {
  const dialog = useFileDialog({
    accept,
    label: t("Choose a file"),
    onPick: onChange,
  })

  return (
    <>
      {dialog.input}
      <Attachment
        className="w-full"
        state={invalid ? "error" : file ? "done" : "idle"}
      >
        <AttachmentMedia>
          {file ? <FileIcon /> : <UploadIcon />}
        </AttachmentMedia>
        <AttachmentContent>
          <AttachmentTitle>{file?.name ?? t("Choose a file")}</AttachmentTitle>
          <AttachmentDescription>
            {file ? formatBytes(file.size) : t("From this device")}
          </AttachmentDescription>
        </AttachmentContent>
        {file && (
          <AttachmentActions>
            <AttachmentAction
              aria-label={t("Remove file")}
              onClick={() => onChange(undefined)}
            >
              <XIcon />
            </AttachmentAction>
          </AttachmentActions>
        )}
        <AttachmentTrigger
          aria-label={
            file ? t("Replace {name}", { name: file.name }) : t("Choose a file")
          }
          onClick={dialog.open}
        />
      </Attachment>
    </>
  )
}
