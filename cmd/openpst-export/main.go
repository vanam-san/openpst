// Command openpst-export saves the emails, attachments or properties of an Outlook data file from
// the command line. It never changes the file.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"golang.org/x/term"

	"github.com/vanam-san/openpst/internal/export"
	"github.com/vanam-san/openpst/internal/ingest"
	"github.com/vanam-san/openpst/internal/pst"
)

const usage = `Saves the emails, attachments or properties of an Outlook data file (PST or OST).
The file itself is never changed.

  openpst-export [options] emails|attachments|properties|folders <file>

  openpst-export emails mail.pst
  openpst-export -folder Inbox/Projects -format eml -to C:\Export emails mail.pst
  openpst-export folders mail.pst

A file with a password asks for it. The password can also come from another program's output.

Names for -name can use {date} {time} {subject} {from} {to} {folder} {number}.

Options:
`

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(1)
	}
}

func run(args []string, in *os.File, out, log io.Writer) error {
	o := export.Default()
	set := flag.NewFlagSet("openpst-export", flag.ContinueOnError)
	set.SetOutput(log)
	set.Usage = func() { fmt.Fprint(log, usage); set.PrintDefaults() }
	folder := set.String("folder", "", "only this folder; a part of its path is enough")
	target := set.String("to", "", "folder to save in (default \"<file> export\" beside the file)")
	only := set.Bool("only", false, "leave out the folders inside")
	flat := set.Bool("flat", false, "save everything in one folder")
	set.StringVar(&o.Format, "format", o.Format, "html, eml, msg, txt or original")
	set.StringVar(&o.Name, "name", o.Name, "pattern for file names")
	set.BoolVar(&o.Files, "files", false, "also save each email's attachments as files")
	set.BoolVar(&o.Hidden, "hidden", false, "also save attachments that Outlook does not show")
	set.BoolVar(&o.Headers, "headers", false, "html: include the internet headers")
	set.BoolVar(&o.Properties, "properties", false, "html: include all properties")
	set.BoolVar(&o.Embed, "embed", false, "html: put attachments into the page")
	if err := set.Parse(args); err != nil {
		return err
	}
	if set.NArg() != 2 {
		set.Usage()
		return flag.ErrHelp
	}
	o.What, o.Subfolders, o.Keep = set.Arg(0), !*only, !*flat
	if o.What != "folders" && o.Valid().What != o.What || o.Valid().Format != o.Format {
		set.Usage()
		return flag.ErrHelp
	}
	path := set.Arg(1)
	f, err := pst.Open(path)
	if err != nil {
		return errors.New(ingest.Describe(err))
	}
	defer f.Close()
	if err := unlock(f, in, log); err != nil {
		return err
	}
	folders := f.Folders()
	if o.What == "folders" {
		for _, x := range folders {
			if x.Path != "" && !x.Hidden {
				fmt.Fprintf(out, "%8d  %s\n", x.Count, x.Path)
			}
		}
		return nil
	}
	var id pst.NID
	if *folder != "" {
		if id, err = match(folders, *folder); err != nil {
			return err
		}
	}
	dir := *target
	if dir == "" {
		dir = strings.TrimSuffix(path, filepath.Ext(path)) + " export"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	last := -1
	r, err := export.Folder(ctx, f, id, dir, o, func(done, total int) {
		if percent := done * 100 / max(1, total); percent != last {
			last = percent
			fmt.Fprintf(log, "\r%d%%", percent)
		}
	})
	fmt.Fprint(log, "\r")
	for _, p := range r.Problems {
		fmt.Fprintln(log, p)
	}
	if more := r.Failed - len(r.Problems); more > 0 {
		fmt.Fprintf(log, "and %d more problems\n", more)
	}
	if errors.Is(err, context.Canceled) {
		err = errors.New("Stopped.")
	}
	fmt.Fprintf(out, "%d files saved in %s\n", r.Saved, r.Path)
	return err
}

func unlock(f *pst.File, in *os.File, log io.Writer) error {
	if !f.Protected() {
		return nil
	}
	fmt.Fprint(log, "Password: ")
	var password string
	if term.IsTerminal(int(in.Fd())) {
		b, err := term.ReadPassword(int(in.Fd()))
		fmt.Fprintln(log)
		if err != nil {
			return err
		}
		password = string(b)
	} else {
		line, err := bufio.NewReader(in).ReadString('\n')
		if err != nil && line == "" {
			return errors.New("This file needs its password.")
		}
		password = strings.TrimRight(line, "\r\n")
	}
	if !f.CheckPassword(password) {
		return errors.New("The password is wrong.")
	}
	return nil
}

// match finds a folder by its path, or by a part of it when only one folder has that.
func match(folders []pst.Folder, want string) (pst.NID, error) {
	want = strings.ToLower(strings.Trim(strings.ReplaceAll(want, `\`, "/"), "/"))
	var found []pst.Folder
	for _, x := range folders {
		path := strings.ToLower(x.Path)
		if path == want && path != "" {
			return x.ID, nil
		}
		if strings.Contains(path, want) {
			found = append(found, x)
		}
	}
	if len(found) == 0 {
		return 0, errors.New("There is no folder with this name. \"openpst-export folders\" lists them.")
	}
	// The first is the shortest path, which holds the others if they are inside it.
	for _, x := range found[1:] {
		if !strings.HasPrefix(x.Path, found[0].Path+"/") {
			return 0, fmt.Errorf("More than one folder has this name, such as %q and %q. Give more of the path.", found[0].Path, x.Path)
		}
	}
	return found[0].ID, nil
}
