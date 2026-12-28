package main

import (
	"embed"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/vanam-san/openpst/internal/app"
)

// The version is kept in the information Windows shows about the file.
//
//go:embed build/windows/info.json
var info []byte

func version() string {
	var v struct {
		Fixed struct {
			Version string `json:"product_version"`
		} `json:"fixed"`
	}
	_ = json.Unmarshal(info, &v)
	return v.Fixed.Version
}

// Wails serves the Vite bundle from the executable in production.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	config, data, indexDir, err := folders()
	if err != nil {
		log.Fatal(err)
	}
	if len(os.Args) == 2 && os.Args[1] == "--delete-index" { // from the uninstaller
		if err := app.DeleteIndex(config, indexDir); err != nil {
			log.Fatal(err)
		}
		return
	}
	var (
		service *app.Service
		window  *application.WebviewWindow
	)
	wails := application.New(application.Options{
		Name:        "OpenPST",
		Description: "Search and read Outlook PST and OST files without Outlook",
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
			Middleware: func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/attachment" {
						service.ServeHTTP(w, r)
						return
					}
					next.ServeHTTP(w, r)
				})
			},
			DisableLogging: true,
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "app.openpst.desktop",
			OnSecondInstanceLaunch: func(second application.SecondInstanceData) {
				if len(second.Args) > 1 {
					paths := second.Args[1:]
					for i, p := range paths {
						if !filepath.IsAbs(p) {
							paths[i] = filepath.Join(second.WorkingDir, p)
						}
					}
					service.Receive(paths)
				}
				if window != nil {
					window.Restore()
					window.Focus()
				}
			},
		},
		Windows: application.WindowsOptions{
			WebviewUserDataPath: filepath.Join(data, "webview"),
			// The app never needs the network, so its web view can't resolve any other address.
			AdditionalBrowserArgs: append(browserArgs, "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE wails.localhost"),
		},
		// Wails calls this only for some ways of closing. Close does its work once.
		OnShutdown: func() { service.Close() },
	})
	service = app.New(newDesktop(wails), version(), config, indexDir)
	wails.RegisterService(application.NewService(service))

	window = wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "OpenPST",
		Width:            1280,
		Height:           840,
		MinWidth:         960,
		MinHeight:        600,
		URL:              "/",
		EnableFileDrop:   true,
		BackgroundColour: background(service.Dark(wails.Env.IsDarkMode())),
	})
	window.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		paths := e.Context().DroppedFiles()
		go func() {
			rejected, err := service.AddFiles(paths)
			if err != nil {
				rejected = []app.Rejected{{Name: "Files", Reason: err.Error()}}
			}
			wails.Event.Emit("dropped", rejected)
		}()
	})
	service.Receive(os.Args[1:])

	err = wails.Run()
	service.Close()
	if err != nil {
		log.Fatal(err)
	}
}

// background avoids a flash of the wrong colour before the first screen is drawn.
func background(dark bool) application.RGBA {
	if dark {
		return application.NewRGB(0x10, 0x18, 0x1D)
	}
	return application.NewRGB(0xEE, 0xF2, 0xF4)
}

// folders returns where settings, web view files and a new search index are kept. OPENPST_HOME
// replaces them all, for testing and for running from a USB drive.
func folders() (config, data, indexDir string, err error) {
	if home := os.Getenv("OPENPST_HOME"); home != "" {
		return home, home, home, nil
	}
	if config, err = os.UserConfigDir(); err != nil {
		return "", "", "", err
	}
	if data, err = os.UserCacheDir(); err != nil {
		return "", "", "", err
	}
	exe, err := os.Executable()
	if err != nil {
		return "", "", "", err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", "", err
	}
	config, data = filepath.Join(config, "OpenPST"), filepath.Join(data, "OpenPST")
	return config, data, app.DefaultIndexDir(filepath.Dir(exe), data, home), nil
}
