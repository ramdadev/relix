import { UploadIcon } from "lucide-react"
import { useEffect, useState } from "react"

import { t } from "@/i18n"
import { addDraftFiles } from "@/lib/drafts"
import { useAction } from "@/lib/queries"

const hasFiles = (event: { dataTransfer: DataTransfer | null }) =>
  event.dataTransfer?.types.includes("Files") ?? false

/** Folders look like files here, but can't be read. */
function droppedFiles({ items }: DataTransfer) {
  return [...items]
    .filter((item) => !item.webkitGetAsEntry()?.isDirectory)
    .flatMap((item) => item.getAsFile() ?? [])
}

/** The open chat, which takes files that are dropped anywhere on it. */
export function DropZone({
  deviceId,
  chat,
  name,
  disabled,
  children,
}: {
  deviceId: string
  chat: string
  name: string
  disabled: boolean
  children: React.ReactNode
}) {
  const [over, setOver] = useState(false)
  const add = useAction((files: File[]) => addDraftFiles(deviceId, chat, files))

  // The browser would leave Relix to open a file that is dropped beside the chat.
  useEffect(() => {
    const ignore = (event: DragEvent) => {
      if (!hasFiles(event) || event.defaultPrevented) return
      event.preventDefault()
      event.dataTransfer!.dropEffect = "none"
    }
    window.addEventListener("dragover", ignore)
    window.addEventListener("drop", ignore)
    return () => {
      window.removeEventListener("dragover", ignore)
      window.removeEventListener("drop", ignore)
    }
  }, [])

  return (
    <div
      className="relative flex h-full flex-col"
      onDragOver={(event) => {
        if (disabled || !hasFiles(event)) return
        event.preventDefault()
        event.dataTransfer.dropEffect = "copy"
        setOver(true)
      }}
      onDragLeave={(event) => {
        // Moving on to something inside the chat isn't leaving it.
        if (!event.currentTarget.contains(event.relatedTarget as Node | null)) {
          setOver(false)
        }
      }}
      onDrop={(event) => {
        if (disabled || !hasFiles(event)) return
        event.preventDefault()
        setOver(false)
        const files = droppedFiles(event.dataTransfer)
        if (files.length) add.mutate(files)
      }}
    >
      {children}
      {over && (
        <div className="pointer-events-none absolute inset-2 z-20 flex flex-col items-center justify-center gap-2 rounded-lg border-2 border-dashed border-primary bg-background/90 p-4 text-center">
          <UploadIcon className="size-8 text-primary" />
          <p className="font-medium">
            {t("Drop files to send to {name}", { name })}
          </p>
          <p className="text-sm text-muted-foreground">
            {t("Nothing is sent until you press Send.")}
          </p>
        </div>
      )}
    </div>
  )
}
