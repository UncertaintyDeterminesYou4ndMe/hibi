//go:build !darwin

package main

// processAlive is false: Hibi lists Claude Code's sessions on macOS only.
func processAlive(int) bool { return false }
