package main

import "strings"

func deviceName(a ADB) string {
	n, _ := a.sh("settings", "get", "global", "device_name")
	n = strings.TrimSpace(n)
	if n == "null" {
		return ""
	}
	return n
}
