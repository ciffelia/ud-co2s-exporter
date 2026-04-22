package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	if len(os.Args) < 2 || len(os.Args) > 3 {
		log.Fatalf("usage: %v /path/to/serial_device [listen_addr]", os.Args[0])
	}
	device := os.Args[1]
	listenAddr := ":9126"
	if len(os.Args) == 3 {
		listenAddr = os.Args[2]
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM)
	defer stop()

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
	defer func() {
		if err := stopDevice(p, s); err != nil {
			log.Panicf("failed to stop device: %+v", err)
		}
	}()
	log.Println("device started")

	server := startMetricsServer(listenAddr)
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			log.Printf("failed to stop metrics server: %+v", err)
		}
	}()
	log.Printf("metrics server listening on %s", listenAddr)

	// Stop the device when the process receives a termination signal.
	go func() {
		<-ctx.Done()

		// send STP command
		if _, err := p.Write([]byte("STP\r\n")); err != nil {
			log.Printf("failed to send STP command: %+v", err)
		}
	}()

	for s.Scan() {
		text := s.Text()
		ts := time.Now()

		if strings.HasPrefix(text, "OK STP") {
			// the device was stopped by STP command (due to SIGINT)
			log.Println("device stopped")
			p.Close()
			os.Exit(130)
		}

		msg, err := parseMessage(text)
		if err != nil {
			log.Panicf("failed to parse message `%v`: %+v", text, err)
		}

		UpdateMetrics(ts, msg)
	}

	if s.Err() == nil {
		log.Panicf("failed to read from serial device: reached EOF")
	}
	log.Panicf("failed to read from serial device: %+v", s.Err())
}

func startMetricsServer(addr string) *http.Server {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())

	server := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Panicf("failed to listen for metrics requests: %+v", err)
		}
	}()

	return server
}
