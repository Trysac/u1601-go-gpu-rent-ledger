package main

import (
	"os"

	"github.com/Trysac/u1601-go-gpu-rent-ledger"
)

func main() {
	os.Exit(gogpurentledger.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
