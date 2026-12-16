package main

import (
	"fmt"
	"os"
	"strconv"
)

func main() {
	n, _ := strconv.ParseUint(os.Args[1], 10, 64)
	x, a := uint64(1), uint64(0)
	for i := uint64(0); i < n; i++ {
		x = x * 48271 % 2147483647
		a = (a + x) % 1000000007
	}
	fmt.Println(a)
}
