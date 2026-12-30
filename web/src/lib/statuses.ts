import { useQuery } from "@tanstack/react-query"

import { deviceApi } from "@/lib/api"
import { keys, queryClient } from "@/lib/queries"

/** The chat that events about one's own status updates belong to. */
export const STATUS_CHAT = "status@broadcast"

const statusesKey = (deviceId: string) => keys.device(deviceId, "statuses")

/** What this number posted and people can still see. Reloads so that the time left stays right. */
export const useStatuses = (deviceId: string) =>
  useQuery({
    queryKey: statusesKey(deviceId),
    queryFn: deviceApi(deviceId).statuses,
    refetchInterval: 60_000,
  })

export const refreshStatuses = (deviceId: string) =>
  queryClient.invalidateQueries({ queryKey: statusesKey(deviceId) })
