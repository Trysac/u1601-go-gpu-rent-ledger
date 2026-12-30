// Package gogpurentledger works out what a rented GPU really cost.
//
// It reads rentals and requests as JSON Lines, computes the exact cost,
// start-up, busy and idle time of each rental, the cost per request and per
// million output tokens, and the output tokens per rented hour from which
// renting is cheaper than paying per token. Reports are written as a text
// table, JSON or Markdown with the same figures.
package gogpurentledger
