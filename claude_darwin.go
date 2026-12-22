package main

import "syscall"

// processAlive reports whether a process of the user runs.
func processAlive(pid int) bool { return pid > 0 && syscall.Kill(pid, 0) == nil }
