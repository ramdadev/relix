import { useParams } from "react-router"

import type { Device } from "@/lib/types"

const STORAGE_KEY = "relix_device"

/** The device in the URL. Only call this from routes under /d/:deviceId. */
export function useDeviceId() {
  const { deviceId } = useParams()
  if (!deviceId) throw new Error("useDeviceId needs a :deviceId route")
  return deviceId
}

const lastDeviceId = () => localStorage.getItem(STORAGE_KEY)
export const rememberDeviceId = (id: string) =>
  localStorage.setItem(STORAGE_KEY, id)

/** The number last opened in this browser, or the first one that is linked. */
export function preferredDevice(devices: Device[]) {
  const linked = devices.filter((device) => device.phone)
  const last = lastDeviceId()
  return linked.find((device) => device.id === last) ?? linked[0]
}

export const devicePath = (deviceId: string, page = "inbox") =>
  `/d/${encodeURIComponent(deviceId)}/${page}`
