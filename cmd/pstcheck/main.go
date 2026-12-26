// Command pstcheck reads every email in a PST and reports what it found. It never changes the file.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/vanam-san/openpst/internal/pst"
)

func main() {
	verbose := flag.Bool("v", false, "list folders and every problem")
	attachments := flag.Bool("attachments", false, "also read the contents of every attachment")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: pstcheck [-v] [-attachments] file.pst ...")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}
	failed := false
	for _, path := range flag.Args() {
		if err := check(path, *verbose, *attachments); err != nil {
			fmt.Printf("%s\n  Can't open: %v\n\n", filepath.Base(path), err)
			failed = true
		}
	}
	if failed {
		os.Exit(1)
	}
}

func check(path string, verbose, attachments bool) error {
	start := time.Now()
	f, err := pst.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	c := f.Contents()

	var (
		mu                   sync.Mutex
		wg                   sync.WaitGroup
		read, files, damaged int
		bytes                int64
		problems             = c.Problems
		queue                = make(chan pst.MessageRef, 64)
	)
	for range min(4, runtime.NumCPU()) {
		wg.Go(func() {
			for ref := range queue {
				m, err := f.Read(ref)
				var bad []error
				if err != nil {
					bad = append(bad, err)
				} else {
					bad = m.Problems
					for _, a := range m.Attachments {
						if attachments && a.Message == nil {
							if err := a.Save(io.Discard); err != nil {
								bad = append(bad, fmt.Errorf("%s: %w", a.Name, err))
							}
						}
					}
				}
				mu.Lock()
				if err == nil {
					read++
					files += len(m.Attachments)
					for _, a := range m.Attachments {
						bytes += a.Size
					}
				}
				if len(bad) > 0 {
					damaged++
				}
				for _, err := range bad {
					problems = append(problems, fmt.Errorf("email %#x: %w", uint32(ref.ID), err))
				}
				mu.Unlock()
			}
		})
	}
	for _, ref := range c.Messages {
		queue <- ref
	}
	close(queue)
	wg.Wait()
	took := time.Since(start)

	password := "no"
	if f.Protected() {
		password = "yes"
	}
	fmt.Printf("%s\n", filepath.Base(path))
	fmt.Printf("  Format       %s, encoding %s, %.1f MB\n", f.Format(), f.Encoding(), float64(info.Size())/(1<<20))
	fmt.Printf("  Password     %s\n", password)
	fmt.Printf("  Folders      %d\n", len(c.Folders))
	fmt.Printf("  Items        %d read of %d\n", read, len(c.Messages))
	fmt.Printf("  Attachments  %d, %.1f MB\n", files, float64(bytes)/(1<<20))
	fmt.Printf("  Damaged      %d items, %d problems\n", damaged, len(problems))
	fmt.Printf("  Time         %s (%.0f items a second)\n\n", took.Round(time.Millisecond), float64(read)/took.Seconds())
	if verbose {
		counts := map[pst.NID]int{}
		for _, m := range c.Messages {
			counts[m.Folder]++
		}
		for _, folder := range c.Folders {
			note := ""
			if counts[folder.ID] != folder.Count {
				note = fmt.Sprintf("  (the folder says %d)", folder.Count)
			}
			fmt.Printf("  %7d  %s%s\n", counts[folder.ID], folder.Path, note)
		}
		for _, err := range problems {
			fmt.Println("  !", err)
		}
		fmt.Println()
	}
	return nil
}
