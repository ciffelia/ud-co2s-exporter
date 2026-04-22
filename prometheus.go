package main

import (
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type metrics struct {
	co2               prometheus.Gauge
	temperature       prometheus.Gauge
	humidity          prometheus.Gauge
	lastReadTimestamp prometheus.Gauge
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
	}
	return m
}

func updateMetrics(m *metrics, ts time.Time, msg *message) {
	m.co2.Set(float64(msg.co2))
	m.temperature.Set(msg.temperature)
	m.humidity.Set(msg.humidity)
	m.lastReadTimestamp.Set(float64(ts.Unix()))
}

func createMetricsServer(addr string) (*http.Server, *metrics) {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	m := newMetrics(reg)

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))

	server := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	return server, m
}
