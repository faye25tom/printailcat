//go:build !windows

package main

import "log"

func notifyFatal(_ bool, title, msg string) {
	log.Printf("%s: %s", title, msg)
}
