import { t } from "@/i18n"

async function render(
  file: Blob,
  size: number,
  type: "image/jpeg" | "image/webp",
  fit: "cover" | "contain"
) {
  const bitmap = await createImageBitmap(file).catch(() => {
    throw new Error(t("That file isn't an image this browser can read."))
  })
  const canvas = document.createElement("canvas")
  canvas.width = canvas.height = size
  const context = canvas.getContext("2d")!
  if (type === "image/jpeg") {
    context.fillStyle = "white"
    context.fillRect(0, 0, size, size)
  }
  const pick = fit === "cover" ? Math.max : Math.min
  const scale = pick(size / bitmap.width, size / bitmap.height)
  const width = bitmap.width * scale
  const height = bitmap.height * scale
  context.drawImage(
    bitmap,
    (size - width) / 2,
    (size - height) / 2,
    width,
    height
  )
  bitmap.close()
  const blob = await new Promise<Blob | null>((resolve) =>
    canvas.toBlob(resolve, type, 0.9)
  )
  if (blob?.type !== type) {
    throw new Error(t("This browser can't convert that image."))
  }
  return blob
}

/** WhatsApp only accepts square JPEGs for profile and group photos. */
export const toProfileJpeg = (file: Blob) =>
  render(file, 640, "image/jpeg", "cover")

/** WebP files are sent untouched so animated stickers keep their frames. */
export async function toSticker(file: File) {
  if (file.type === "image/webp") return file
  const blob = await render(file, 512, "image/webp", "contain")
  return new File([blob], "sticker.webp", { type: "image/webp" })
}

/** Turns a picture that WhatsApp can't show, such as WebP, into a JPEG of the same size. */
export async function toPhoto(file: File) {
  const bitmap = await createImageBitmap(file)
  const canvas = document.createElement("canvas")
  canvas.width = bitmap.width
  canvas.height = bitmap.height
  const context = canvas.getContext("2d")!
  context.fillStyle = "white"
  context.fillRect(0, 0, bitmap.width, bitmap.height)
  context.drawImage(bitmap, 0, 0)
  bitmap.close()
  const blob = await new Promise<Blob | null>((resolve) =>
    canvas.toBlob(resolve, "image/jpeg", 0.92)
  )
  if (!blob) throw new Error(t("This browser can't convert that image."))
  const name = file.name.replace(/\.\w+$/, "") + ".jpg"
  return new File([blob], name, { type: blob.type })
}
