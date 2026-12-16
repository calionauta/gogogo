package main

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
)

func main() {
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		os.Exit(1)
	}
	var sum, max, n uint64
	if len(data) > 0 {
		data = bytes.TrimSuffix(data, []byte("\n"))
		for i, line := range bytes.Split(data, []byte("\n")) {
			v, err := strconv.ParseUint(string(line), 10, 64)
			if err != nil || v > math.MaxUint64-sum {
				fmt.Fprintf(os.Stderr, "error: line %d\n", i+1)
				os.Exit(2)
			}
			sum, n = sum+v, n+1
			if v > max {
				max = v
			}
		}
	}
	fmt.Printf("sum=%d max=%d n=%d\n", sum, max, n)
}
