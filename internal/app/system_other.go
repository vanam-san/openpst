//go:build !windows

package app

import "os/exec"

func findBrowser() string {
	for _, name := range []string{"microsoft-edge", "chromium", "google-chrome"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}

func hideWindow(*exec.Cmd) {}
