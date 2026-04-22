package main

import (
	"bufio"
	"context"
	"io"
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
	device, listenAddr := parseArgs()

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
	port, err := openSerialPort(device)
	if err != nil {
		log.Panicf("failed to open serial device `%v`: %+v", device, err)
	}
	defer port.Close()
	log.Println("serial port opened")

	// Start reading from the device and updating metrics.
	scanner, err := startDevice(port)
	if err != nil {
		log.Panicf("failed to start device: %+v", err)
	}
	defer func() {
		// stopDevice cannot be used here because the scanner may be used in a separate goroutine
		if _, err := port.Write([]byte("STP\r\n")); err != nil {
			log.Panicf("failed to stop device: %+v", err)
		}
		// TODO: check response from device to confirm it has stopped
	}()
	scanCh := backgroundScan(scanner)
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
		// Wait for termination signal, message from scanner, or server error.
		select {
		case <-ctx.Done():
			shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()

			log.Println("shutting down HTTP server...")
			if err := server.Shutdown(shutdownCtx); err != nil {
				log.Panicf("failed to shutdown HTTP server: %+v", err)
			}
			return
		case result := <-scanCh:
			if result.Err != nil {
				log.Panicf("failed to read from serial device: %+v", result.Err)
			}

			text := result.Value
			ts := time.Now()

			msg, err := parseMessage(text)
			if err != nil {
				log.Panicf("failed to parse message `%v`: %+v", text, err)
			}

			updateMetrics(m, ts, msg)
		case err := <-serverErrCh:
			log.Panicf("HTTP server error: %+v", err)
		}
	}
}

func parseArgs() (device string, listenAddr string) {
	if len(os.Args) < 2 || len(os.Args) > 3 {
		log.Fatalf("usage: %v /path/to/serial_device [listen_addr]", os.Args[0])
	}

	device = os.Args[1]
	listenAddr = ":9126"
	if len(os.Args) == 3 {
		listenAddr = os.Args[2]
	}
	return
}

func backgroundScan(scanner *bufio.Scanner) <-chan Result[string] {
	ch := make(chan Result[string], 1)

	go func() {
		for scanner.Scan() {
			ch <- Result[string]{Value: scanner.Text(), Err: nil}
		}
		if err := scanner.Err(); err != nil {
			ch <- Result[string]{Value: "", Err: err}
		} else {
			ch <- Result[string]{Value: "", Err: io.EOF}
		}
		close(ch)
	}()

	return ch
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

type Result[T any] struct {
	Value T
	Err   error
}
