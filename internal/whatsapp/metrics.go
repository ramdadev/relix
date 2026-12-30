package whatsapp

import "github.com/prometheus/client_golang/prometheus"

var (
	metricMessagesSent = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "relix_messages_sent_total",
		Help: "Total messages sent through Relix",
	}, []string{"device_id"})

	metricMessagesReceived = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "relix_messages_received_total",
		Help: "Total incoming messages forwarded to webhook",
	}, []string{"device_id"})

	metricWebhookDeliveries = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "relix_webhook_deliveries_total",
		Help: "Total webhook delivery attempts by outcome",
	}, []string{"device_id", "status"})

	metricDevicesConnected = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "relix_devices_connected",
		Help: "Number of currently connected devices",
	})
)

func init() {
	prometheus.MustRegister(
		metricMessagesSent,
		metricMessagesReceived,
		metricWebhookDeliveries,
		metricDevicesConnected,
	)
}
