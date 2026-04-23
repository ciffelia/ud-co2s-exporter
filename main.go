package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	portName, listenAddr := parseArgs()

	signals := []os.Signal{syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM}
	ctx, stop := signal.NotifyContext(context.Background(), signals...)
	defer stop()

	// Set up Prometheus metrics registry and collectors.
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	m := newMetrics(reg)

	// Open serial port to the UD-CO2S device.
	device, err := newUdco2s(portName)
	if err != nil {
		log.Panicf("failed to connect to UD-CO2S device `%v`: %+v", portName, err)
	}
	defer device.close(context.WithoutCancel(ctx))
	log.Println("serial port opened")

	// Start reading from the device and updating metrics.
	if err := device.start(ctx); err != nil {
		log.Panicf("failed to start device: %+v", err)
	}
	defer func() {
		if err := device.stop(context.WithoutCancel(ctx)); err != nil {
			log.Panicf("failed to stop device: %+v", err)
		}
	}()
	log.Println("device started")

	// Start HTTP server for Prometheus metrics.
	server := createServer(listenAddr, reg)
	serverErrCh := make(chan error, 1)
	go func() {
		if err := server.ListenAndServe(); err != nil {
			serverErrCh <- err
		}
	}()
	log.Printf("HTTP server listening on %s", listenAddr)

	for {
		// Wait for termination signal, readings from scanner, or server error.
		select {
		case <-ctx.Done():
			shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()

			log.Println("shutting down HTTP server...")
			if err := server.Shutdown(shutdownCtx); err != nil {
				log.Panicf("failed to shutdown HTTP server: %+v", err)
			}
			return
		case result := <-device.scanCh:
			if result.Err != nil {
				log.Panicf("failed to read from serial device: %+v", result.Err)
			}

			text := string(result.Value)
			ts := time.Now()

			readings, err := parseReadings(text)
			if err != nil {
				log.Panicf("failed to parse readings `%v`: %+v", text, err)
			}

			updateMetrics(m, ts, readings)
		case err := <-serverErrCh:
			log.Panicf("HTTP server error: %+v", err)
		}
	}
}

func parseArgs() (portName string, listenAddr string) {
	if len(os.Args) < 2 || len(os.Args) > 3 {
		log.Fatalf("usage: %v /path/to/serial_device [listen_addr]", os.Args[0])
	}

	portName = os.Args[1]
	listenAddr = ":9126"
	if len(os.Args) == 3 {
		listenAddr = os.Args[2]
	}
	return
}

func createServer(addr string, reg *prometheus.Registry) *http.Server {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))

	server := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	return server
}
