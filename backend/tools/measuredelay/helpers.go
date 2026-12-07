package main

import (
	"fmt"
	"os"
	"time"
)

// clock writes a time as hours, minutes and seconds in local time.
func clock(t time.Time) string { return t.Local().Format("15:04:05") }

// getenv is the environment variable key, or def when it is not set.
func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// fail prints the error and stops the tool.
func fail(err error) {
	fmt.Fprintln(os.Stderr, "measuredelay:", err)
	os.Exit(1)
}
