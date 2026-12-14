// Package useragent names the browser and operating system in a User-Agent
// header well enough for a person to recognise their own device.
package useragent

import "strings"

// Device is what a User-Agent says about the browser; empty when unknown.
type Device struct {
	Browser string `json:"browser"`
	OS      string `json:"os"`
}

// Order matters: Edge and Opera also claim Chrome, and Chrome claims Safari.
var browsers = []struct{ token, name string }{
	{"Edg", "Edge"},
	{"OPR/", "Opera"},
	{"Firefox/", "Firefox"},
	{"FxiOS/", "Firefox"},
	{"CriOS/", "Chrome"},
	{"Chrome/", "Chrome"},
	{"Safari/", "Safari"},
}

// iOS and Android also claim Mac OS X and Linux.
var systems = []struct{ token, name string }{
	{"iPhone", "iOS"},
	{"iPad", "iPadOS"},
	{"Android", "Android"},
	{"Windows", "Windows"},
	{"CrOS", "ChromeOS"},
	{"Mac OS X", "macOS"},
	{"Linux", "Linux"},
}

// Parse reads the browser and operating system from a User-Agent header.
func Parse(ua string) Device {
	var d Device
	for _, b := range browsers {
		if strings.Contains(ua, b.token) {
			d.Browser = b.name
			break
		}
	}
	for _, s := range systems {
		if strings.Contains(ua, s.token) {
			d.OS = s.name
			break
		}
	}
	return d
}
