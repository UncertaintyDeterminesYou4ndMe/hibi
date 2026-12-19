//go:build !darwin

package main

import "time"

// activitySupported is false: other systems do not report these yet, so
// nothing holds presence or defers a prompt, and the settings do not offer
// autoSense.ActivityAware.
var activitySupported = false

func displayHeldAwake() (bool, string) { return false, "" }
func microphoneInUse() bool            { return false }
func sinceKeyPress() time.Duration     { return time.Hour }
