//go:build !unix

package terminal

// SettleInput does nothing where there is no termios to drain.
func SettleInput() {}
