// Package gogpurentledger is a small, dependency-free Go library: Works out what a rented GPU really cost per request and per million tokens, with its start-up and idle time
//
// The public API is every exported identifier of this root package. Functions are pure: they do
// no I/O, keep no global mutable state and report invalid input through returned errors.
package gogpurentledger
