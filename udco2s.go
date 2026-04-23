package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.bug.st/serial"
)

type udco2s struct {
	port   serial.Port
	scanCh <-chan result[[]byte]
}

type udco2sReadings struct {
	co2         int64
	humidity    float64
	temperature float64
}

func newUdco2s(portName string) (*udco2s, error) {
	p, err := serial.Open(portName, &serial.Mode{
		BaudRate: 115200,
		DataBits: 8,
		StopBits: serial.OneStopBit,
		Parity:   serial.NoParity,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to open serial port: %w", err)
	}

	if err := p.SetReadTimeout(10 * time.Second); err != nil {
		return nil, fmt.Errorf("failed to set read timeout: %w", err)
	}

	return &udco2s{
		port:   p,
		scanCh: nil,
	}, nil
}

func (d *udco2s) close(ctx context.Context) error {
	if d.port == nil {
		return fmt.Errorf("device is already closed")
	}

	if d.scanCh != nil {
		if err := d.stop(ctx); err != nil {
			return fmt.Errorf("failed to stop device: %w", err)
		}
	}

	if err := d.port.Close(); err != nil {
		return fmt.Errorf("failed to close serial port: %w", err)
	}

	d.port = nil

	return nil
}

func (d *udco2s) start(ctx context.Context) error {
	if d.port == nil {
		return fmt.Errorf("device is closed")
	}
	if d.scanCh != nil {
		return fmt.Errorf("device is already started")
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	d.scanCh = backgroundScan(bufio.NewScanner(d.port))

	if err := d.sendAndScan(ctx, "STP"); err != nil {
		return fmt.Errorf("failed to execute STP command: %w", err)
	}

	if err := d.sendCommand("STA"); err != nil {
		return fmt.Errorf("failed to send STA command: %w", err)
	}
	time.Sleep(100 * time.Millisecond)
	if err := d.scanResponse(ctx); err != nil {
		_ = d.sendCommand("STP")
		return fmt.Errorf("failed to receive response for STA command: %w", err)
	}

	return nil
}

func (d *udco2s) stop(ctx context.Context) error {
	if d.port == nil {
		return fmt.Errorf("device is closed")
	}
	if d.scanCh == nil {
		return fmt.Errorf("device is not started")
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := d.sendAndScan(ctx, "STP"); err != nil {
		return fmt.Errorf("failed to send STP command: %w", err)
	}

	d.scanCh = nil

	return nil
}

func (d *udco2s) sendAndScan(ctx context.Context, command string) error {
	if d.port == nil {
		return fmt.Errorf("device is closed")
	}
	if d.scanCh == nil {
		return fmt.Errorf("device is not started")
	}

	if err := d.sendCommand(command); err != nil {
		return fmt.Errorf("failed to send %s command: %w", command, err)
	}
	time.Sleep(100 * time.Millisecond)
	if err := d.scanResponse(ctx); err != nil {
		return fmt.Errorf("failed to receive response for %s command: %w", command, err)
	}

	return nil
}

func (d *udco2s) sendCommand(command string) error {
	if d.port == nil {
		return fmt.Errorf("device is closed")
	}

	msg := command + "\r\n"
	n, err := io.WriteString(d.port, msg)
	if err != nil {
		return fmt.Errorf("failed to write to device: %w", err)
	}
	if n != len(msg) {
		return fmt.Errorf("failed to write to device: %w", io.ErrShortWrite)
	}

	return nil
}

func (d *udco2s) scanResponse(ctx context.Context) error {
	if d.scanCh == nil {
		return fmt.Errorf("device is not started")
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case result, ok := <-d.scanCh:
		if !ok {
			return fmt.Errorf("scanner stopped")
		}
		if result.Err != nil {
			return fmt.Errorf("failed to read from device: %w", result.Err)
		}

		t := string(result.Value)
		if strings.HasPrefix(t, "OK") {
			return nil
		} else if strings.HasPrefix(t, "NG") {
			return fmt.Errorf("device responded with NG")
		}
		return fmt.Errorf("unexpected response from device: `%v`", t)
	}
}

var readingsRegexp = regexp.MustCompile(`^CO2=(\d+),HUM=(\d+(?:\.\d+)?),TMP=(-?\d+(?:\.\d+)?)$`)

func parseReadings(text string) (*udco2sReadings, error) {
	m := readingsRegexp.FindStringSubmatch(text)
	if m == nil {
		return nil, fmt.Errorf("readings do not match expected pattern")
	}

	co2, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return nil, fmt.Errorf("failed to parse CO2 value: %w", err)
	}
	humidity, err := strconv.ParseFloat(m[2], 64)
	if err != nil {
		return nil, fmt.Errorf("failed to parse humidity value: %w", err)
	}
	temperature, err := strconv.ParseFloat(m[3], 64)
	if err != nil {
		return nil, fmt.Errorf("failed to parse temperature value: %w", err)
	}

	return &udco2sReadings{
		co2:         co2,
		humidity:    humidity,
		temperature: temperature,
	}, nil
}
