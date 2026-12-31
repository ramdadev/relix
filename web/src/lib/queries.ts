import {
  QueryClient,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryKey,
} from "@tanstack/react-query"
import { useMemo } from "react"

import { toast } from "@/components/ui/toast"
import { t } from "@/i18n"
import { api, ApiError, deviceApi } from "@/lib/api"
import { deviceName } from "@/lib/format"
import { parseMetrics } from "@/lib/metrics"

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 60_000,
      refetchOnWindowFocus: false,
      retry: (count, error) =>
        error instanceof ApiError && error.status === 0 && count < 2,
    },
  },
})

export const keys = {
  devices: ["devices"] as const,
  metrics: ["metrics"] as const,
  messagesToday: ["messages-today"] as const,
  health: ["health"] as const,
  updates: ["updates"] as const,
  integrations: ["integrations"] as const,
  linkPreviews: ["link-previews"] as const,
  openApi: ["openapi"] as const,
  ai: ["ai"] as const,
  aiSkills: ["ai-skills"] as const,
  history: ["history"] as const,
  labels: ["labels"] as const,
  device: (id: string, ...rest: string[]) => ["device", id, ...rest] as const,
}

export const useDeviceApi = (deviceId: string) =>
  useMemo(() => deviceApi(deviceId), [deviceId])

export const useDevices = () =>
  useQuery({
    queryKey: keys.devices,
    queryFn: api.devices,
    staleTime: 5_000,
    refetchInterval: 10_000,
    refetchOnWindowFocus: true,
    select: (devices) =>
      devices.toSorted((a, b) => deviceName(a).localeCompare(deviceName(b))),
  })

export const useDevice = (deviceId: string) =>
  useDevices().data?.find((device) => device.id === deviceId)

export const useMetrics = () =>
  useQuery({
    queryKey: keys.metrics,
    queryFn: api.metrics,
    select: parseMetrics,
    refetchInterval: 15_000,
  })

/** Counts from midnight where the browser is. */
export const useMessagesToday = () =>
  useQuery({
    queryKey: keys.messagesToday,
    queryFn: () => api.messageStats(new Date(new Date().setHours(0, 0, 0, 0))),
    staleTime: 5_000,
    refetchInterval: 15_000,
    refetchOnWindowFocus: true,
  })

/** Whether a newer version exists. The server looks once a day. */
export const useUpdates = () =>
  useQuery({
    queryKey: keys.updates,
    queryFn: api.updates,
    refetchInterval: 60 * 60_000,
  })

export const useAi = () =>
  useQuery({ queryKey: keys.ai, queryFn: api.ai, refetchInterval: 15_000 })

export const useAiSkills = () =>
  useQuery({ queryKey: keys.aiSkills, queryFn: api.aiSkills })

export const useHistorySettings = () =>
  useQuery({ queryKey: keys.history, queryFn: api.history })

export const useLabels = () =>
  useQuery({ queryKey: keys.labels, queryFn: api.labels })

/** Only changes when the server is updated, which reloads the page anyway. */
export const useOpenApi = () =>
  useQuery({
    queryKey: keys.openApi,
    queryFn: api.openApi,
    staleTime: Infinity,
  })

/** The number's own profile photo. */
export const avatarQuery = (deviceId: string) => ({
  queryKey: keys.device(deviceId, "avatar"),
  queryFn: () => deviceApi(deviceId).avatar(),
})

export const useGroups = (deviceId: string, enabled = true) =>
  useQuery({
    queryKey: keys.device(deviceId, "groups"),
    queryFn: deviceApi(deviceId).groups,
    select: (groups) => groups.toSorted((a, b) => a.Name.localeCompare(b.Name)),
    enabled,
  })

type ActionOptions<Vars, Data> = {
  success?: string | ((data: Data, vars: Vars) => string)
  invalidate?: QueryKey[]
  onSuccess?: (data: Data, vars: Vars) => void
}

/** A mutation that reports its outcome in a toast. */
export function useAction<Vars = void, Data = unknown>(
  action: (vars: Vars) => Promise<Data>,
  { success, invalidate = [], onSuccess }: ActionOptions<Vars, Data> = {}
) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: action,
    onSuccess: (data, vars) => {
      invalidate.forEach((queryKey) => client.invalidateQueries({ queryKey }))
      if (success) {
        toast.add({
          type: "success",
          title: typeof success === "string" ? success : success(data, vars),
        })
      }
      onSuccess?.(data, vars)
    },
    onError: (error) =>
      toast.add({
        type: "error",
        title: t("That didn't work"),
        description: error.message,
      }),
  })
}
