export type DeviceMetrics = {
  sent: number
  received: number
  delivered: number
  failed: number
}

const LINE = /^(relix_\w+)\{([^}]*)\}\s+(\S+)$/

/** Sums Relix's Prometheus counters across devices. */
export function parseMetrics(text: string): DeviceMetrics {
  const totals = { sent: 0, received: 0, delivered: 0, failed: 0 }
  for (const line of text.split("\n")) {
    const match = LINE.exec(line)
    if (!match) continue
    const [, name, labels, raw] = match
    const value = Number(raw)
    if (name === "relix_messages_sent_total") totals.sent += value
    if (name === "relix_messages_received_total") totals.received += value
    if (name === "relix_webhook_deliveries_total") {
      if (labels.includes('status="failed"')) totals.failed += value
      else totals.delivered += value
    }
  }
  return totals
}
