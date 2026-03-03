//go:build ignore
// +build ignore

package main

import (
    "fmt"
    "gocv.io/x/gocv"
)

func main() {
    bad := 0
    for i := 0; i < 100; i++ {
        m := gocv.NewMatWithSize(64, 64, gocv.MatTypeCV8U)
        nz := gocv.CountNonZero(m)
        if nz != 0 {
            bad++
            fmt.Printf("iter=%d nonzero=%d\n", i, nz)
        }
        m.Close()
    }
    fmt.Printf("bad_count=%d\n", bad)
}
