package main

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var (
	co2Gauge = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "ud_co2s_co2_ppm",
		Help: "CO2 concentration reported by the UD-CO2S sensor.",
	})
	temperatureGauge = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "ud_co2s_temperature_celsius",
		Help: "Temperature reported by the UD-CO2S sensor.",
	})
	humidityGauge = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "ud_co2s_humidity_percent",
		Help: "Relative humidity reported by the UD-CO2S sensor.",
	})
	lastReadTimestampGauge = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "ud_co2s_last_read_timestamp_seconds",
		Help: "Unix timestamp of the last successfully parsed UD-CO2S sensor reading.",
	})
)

func init() {
	prometheus.MustRegister(co2Gauge)
	prometheus.MustRegister(temperatureGauge)
	prometheus.MustRegister(humidityGauge)
	prometheus.MustRegister(lastReadTimestampGauge)
}

func UpdateMetrics(ts time.Time, msg *message) {
	co2Gauge.Set(float64(msg.co2))
	temperatureGauge.Set(msg.temperature)
	humidityGauge.Set(msg.humidity)
	lastReadTimestampGauge.Set(float64(ts.Unix()))
}
