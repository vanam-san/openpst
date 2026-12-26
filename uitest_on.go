//go:build uitest

package main

// browserArgs lets a test program on this computer drive the screens. Released builds never have it.
var browserArgs = []string{"--remote-debugging-port=9222", "--remote-allow-origins=*"}
