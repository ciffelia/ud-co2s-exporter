package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	os.Exit(run())
}

func run() int {
	if len(os.Args) < 2 || len(os.Args) > 3 {
		log.Fatalf("usage: %v /path/to/serial_device [listen_addr]", os.Args[0])
	}
	device := os.Args[1]
	listenAddr := ":9126"
	if len(os.Args) == 3 {
		listenAddr = os.Args[2]
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	p, err := openSerialPort(device)
	if err != nil {
		log.Panicf("failed to open serial device `%v`: %+v", device, err)
	}
	defer p.Close()
	log.Println("serial port opened")

	s, err := startDevice(p)
	if err != nil {
		log.Panicf("failed to start device: %+v", err)
	}
	deviceStopped := false
	defer func() {
		if deviceStopped {
			return
		}
		if err := stopDevice(p, s); err != nil {
			log.Panicf("failed to stop device: %+v", err)
		}
	}()
	log.Println("device started")

	server, m, err := startMetricsServer(listenAddr)
	if err != nil {
		log.Panicf("failed to listen for metrics requests: %+v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			log.Printf("failed to stop metrics server: %+v", err)
		}
	}()
	log.Printf("metrics server listening on %s", listenAddr)

	// Stop the device when the process receives a termination signal.
	var signalExitCode atomic.Int32
	go func() {
		sig := <-sigCh
		signalExitCode.Store(int32(exitCodeForSignal(sig)))

		// send STP command
		if _, err := p.Write([]byte("STP\r\n")); err != nil {
			log.Printf("failed to send STP command: %+v", err)
		}
	}()

	for s.Scan() {
		text := s.Text()
		ts := time.Now()

		if strings.HasPrefix(text, "OK STP") {
			// the device was stopped by STP command after a termination signal.
			log.Println("device stopped")
			deviceStopped = true
			return int(signalExitCode.Load())
		}

		msg, err := parseMessage(text)
		if err != nil {
			log.Panicf("failed to parse message `%v`: %+v", text, err)
		}

		updateMetrics(m, ts, msg)
	}

	if s.Err() == nil {
		log.Panicf("failed to read from serial device: reached EOF")
	}
	log.Panicf("failed to read from serial device: %+v", s.Err())
	return 1
}

func exitCodeForSignal(sig os.Signal) int {
	if s, ok := sig.(syscall.Signal); ok {
		return 128 + int(s)
	}
	return 1
}

func startMetricsServer(addr string) (*http.Server, *metrics, error) {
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

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, nil, err
	}

	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Panicf("failed to serve metrics requests: %+v", err)
		}
	}()

	return server, m, nil
}
