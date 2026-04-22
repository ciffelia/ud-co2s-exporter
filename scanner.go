package main

import (
	"bufio"
	"bytes"
	"io"
)

type result[T any] struct {
	Value T
	Err   error
}

func backgroundScan(scanner *bufio.Scanner) <-chan result[[]byte] {
	ch := make(chan result[[]byte], 1)

	go func() {
		for scanner.Scan() {
			ch <- result[[]byte]{Value: bytes.Clone(scanner.Bytes())}
		}
		if err := scanner.Err(); err != nil {
			ch <- result[[]byte]{Err: err}
		} else {
			ch <- result[[]byte]{Err: io.EOF}
		}
		close(ch)
	}()

	return ch
}
