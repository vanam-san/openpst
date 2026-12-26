package app

import (
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/vanam-san/openpst/internal/disk"
)

var errNoEdge = errors.New("Microsoft Edge is needed to make a PDF, and it was not found")

// printPDF turns a page into a PDF with the copy of Microsoft Edge that comes with Windows. Edge
// runs without a window, with an empty profile and with no way to reach the network.
func printPDF(page, path string) error {
	browser := findBrowser()
	if browser == "" {
		return errNoEdge
	}
	dir, err := os.MkdirTemp("", "openpst-pdf-*")
	if err != nil {
		return err
	}
	defer func() {
		// Edge can hold its files for a moment after it has finished.
		for range 20 {
			if os.RemoveAll(dir) == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	}()
	source, result := filepath.Join(dir, "email.html"), filepath.Join(dir, "email.pdf")
	if err := os.WriteFile(source, []byte(page), 0o600); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	slashed := filepath.ToSlash(source)
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	cmd := exec.CommandContext(ctx, browser, "--headless=new", "--disable-gpu", "--no-first-run", "--disable-extensions",
		"--disable-background-networking", "--disable-sync", "--host-resolver-rules=MAP * ~NOTFOUND", "--proxy-server=127.0.0.1:9",
		"--user-data-dir="+filepath.Join(dir, "profile"), "--no-pdf-header-footer", "--print-to-pdf="+result,
		(&url.URL{Scheme: "file", Path: slashed}).String())
	hideWindow(cmd)
	if err := cmd.Run(); err != nil {
		return err
	}
	b, err := os.ReadFile(result)
	if err != nil {
		return errors.New("Microsoft Edge did not make the PDF")
	}
	return disk.Replace(path, func(f *os.File) error { _, err := f.Write(b); return err })
}
