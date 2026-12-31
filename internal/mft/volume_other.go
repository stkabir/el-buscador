//go:build !windows

package mft

// Available siempre es false: el índice NTFS solo se lee en Windows.
func Available(string) bool { return false }
