// Command notices writes THIRD_PARTY_NOTICES.txt with the licence of every Go module and frontend
// package that is part of the Windows app.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type part struct{ name, dir string }

func main() {
	log.SetFlags(0)
	parts, err := modules()
	if err != nil {
		log.Fatal(err)
	}
	packages, err := frontend()
	if err != nil {
		log.Fatal(err)
	}
	parts = append(parts, packages...)
	// The npm package of Wails has no licence file of its own. It is part of the same project.
	if i := slices.IndexFunc(parts, func(p part) bool { return strings.HasPrefix(p.name, "github.com/wailsapp/wails/v3 ") }); i >= 0 {
		for k := range parts {
			if strings.HasPrefix(parts[k].name, "@wailsio/runtime ") {
				parts[k].dir = parts[i].dir
			}
		}
	}
	slices.SortFunc(parts, func(a, b part) int { return strings.Compare(a.name, b.name) })

	var b strings.Builder
	b.WriteString("OpenPST includes the following software and fonts.\n")
	for _, p := range parts {
		texts, err := licences(p.dir)
		if err != nil || len(texts) == 0 {
			log.Fatalf("no licence found for %s in %s: %v", p.name, p.dir, err)
		}
		fmt.Fprintf(&b, "\n%s\n%s\n\n%s\n", strings.Repeat("=", 80), p.name, strings.Join(texts, "\n\n"))
	}
	if err := os.WriteFile("THIRD_PARTY_NOTICES.txt", []byte(b.String()), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Println(len(parts), "licences written")
}

// modules lists the Go standard library and the modules compiled into the app.
func modules() ([]part, error) {
	cmd := exec.Command("go", "list", "-deps", "-tags", "production", "-json=Standard,Module", ".", "./cmd/openpst-export", "./cmd/pstcheck")
	cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0")
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	root, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return nil, err
	}
	seen := map[string]part{"go": {"Go", strings.TrimSpace(string(root))}}
	for d := json.NewDecoder(bytes.NewReader(out)); ; {
		var p struct {
			Module *struct {
				Path, Version, Dir string
				Main               bool
			}
		}
		if err := d.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, err
		}
		if p.Module != nil && !p.Module.Main {
			seen[p.Module.Path] = part{p.Module.Path + " " + p.Module.Version, p.Module.Dir}
		}
	}
	var parts []part
	for _, p := range seen {
		parts = append(parts, p)
	}
	return parts, nil
}

// frontend lists the packages in package.json and everything they need.
func frontend() ([]part, error) {
	type manifest struct {
		Name, Version string
		Dependencies  map[string]string
	}
	read := func(dir string) (m manifest, err error) {
		b, err := os.ReadFile(filepath.Join(dir, "package.json"))
		if err == nil {
			err = json.Unmarshal(b, &m)
		}
		return m, err
	}
	seen := map[string]part{}
	var walk func(dir string) error
	walk = func(dir string) error {
		m, err := read(dir)
		if err != nil {
			return err
		}
		for name := range m.Dependencies {
			found := ""
			for at := dir; ; at = filepath.Dir(at) {
				if real, err := filepath.EvalSymlinks(filepath.Join(at, "node_modules", name)); err == nil {
					found = real
					break
				}
				if at == filepath.Dir(at) {
					return fmt.Errorf("%s is not installed", name)
				}
			}
			d, err := read(found)
			if err != nil {
				return err
			}
			key := d.Name + " " + d.Version
			if _, ok := seen[key]; !ok {
				seen[key] = part{key, found}
				if err := walk(found); err != nil {
					return err
				}
			}
		}
		return nil
	}
	dir, err := filepath.Abs("frontend")
	if err != nil {
		return nil, err
	}
	if err := walk(dir); err != nil {
		return nil, err
	}
	var parts []part
	for _, p := range seen {
		parts = append(parts, p)
	}
	return parts, nil
}

var licenceName = regexp.MustCompile(`(?i)^(licen[cs]e|copying|notice|ofl)([.-].*)?$`)

func licences(dir string) ([]string, error) {
	list, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var texts []string
	for _, f := range list {
		if licenceName.MatchString(f.Name()) && !f.IsDir() {
			b, err := os.ReadFile(filepath.Join(dir, f.Name()))
			if err != nil {
				return nil, err
			}
			texts = append(texts, strings.TrimSpace(strings.ReplaceAll(string(b), "\r\n", "\n")))
		}
	}
	return texts, nil
}
