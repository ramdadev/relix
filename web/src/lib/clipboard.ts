import { toast } from "@/components/ui/toast"
import { t } from "@/i18n"

/** navigator.clipboard is missing on plain-HTTP hosts, which self-hosted servers often are. */
export async function copyText(value: string) {
  try {
    if (navigator.clipboard) {
      await navigator.clipboard.writeText(value)
      return true
    }
    const area = document.createElement("textarea")
    area.value = value
    area.style.position = "fixed"
    area.style.opacity = "0"
    const host =
      document.activeElement?.closest("[role=dialog]") ?? document.body
    host.append(area)
    area.select()
    const copied = document.execCommand("copy")
    area.remove()
    if (copied) return true
  } catch {
    // Falls through to the message below.
  }
  toast.add({ type: "error", title: t("Couldn't copy"), description: value })
  return false
}
