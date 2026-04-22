package main

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

type metrics struct {
	co2               prometheus.Gauge
	temperature       prometheus.Gauge
	humidity          prometheus.Gauge
	lastReadTimestamp prometheus.Gauge
	readingsTotal     prometheus.Counter
}

func newMetrics(reg prometheus.Registerer) *metrics {
	m := &metrics{
		co2: promauto.With(reg).NewGauge(prometheus.GaugeOpts{
			Name: "ud_co2s_co2_ppm",
			Help: "CO2 concentration reported by the UD-CO2S sensor.",
		}),
		temperature: promauto.With(reg).NewGauge(prometheus.GaugeOpts{
			Name: "ud_co2s_temperature_celsius",
			Help: "Temperature reported by the UD-CO2S sensor.",
		}),
		humidity: promauto.With(reg).NewGauge(prometheus.GaugeOpts{
			Name: "ud_co2s_humidity_percent",
			Help: "Relative humidity reported by the UD-CO2S sensor.",
		}),
		lastReadTimestamp: promauto.With(reg).NewGauge(prometheus.GaugeOpts{
			Name: "ud_co2s_last_read_timestamp_seconds",
			Help: "Unix timestamp of the last successfully parsed UD-CO2S sensor reading.",
		}),
		readingsTotal: promauto.With(reg).NewCounter(prometheus.CounterOpts{
			Name: "ud_co2s_readings_total",
			Help: "Total number of successfully parsed UD-CO2S sensor readings.",
		}),
	}
	return m
}

func updateMetrics(m *metrics, ts time.Time, msg *udco2sReadings) {
	m.co2.Set(float64(msg.co2))
	m.temperature.Set(msg.temperature)
	m.humidity.Set(msg.humidity)
	m.lastReadTimestamp.Set(float64(ts.Unix()))
	m.readingsTotal.Inc()
}
