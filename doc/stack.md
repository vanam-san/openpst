# Technology stack

Versions come from `go.mod`, `frontend/bun.lock`, `docker/Dockerfile` and `testdata/generator/Generator.csproj`.

## Main parts

| Part | Version | Used for |
| --- | --- | --- |
| Go | 1.26.0 or later, built with 1.26.12 | The program |
| Wails | v3.1.0 | Window, dialogs, and calls between Go and the screens |
| modernc.org/sqlite | v1.64.0 | Search index (SQLite with FTS5, no C compiler needed) |
| nlink-jp/mailparse | v0.3.1 | Reading MSG and EML files |
| golang.org/x/net, sys, text | v0.62.0, v0.49.0, v0.45.0 | HTML parsing, Windows calls, text encodings |
| golang.org/x/term | v0.47.0 | Asking for a password on the command line |
| vue | 3.5.46 | Screens |
| typescript | 5.9.3 | Screens |
| tailwindcss | 4.3.5 | Styles |
| reka-ui | 2.11.0 | Dialogs, menus, tabs and resizable panels |
| @vueuse/core | 15.0.0 | Small Vue helpers |
| lucide-vue-next | 1.0.0 | Icons |
| pdfjs-dist | 6.5.438 | PDF preview |
| @fontsource/ibm-plex-sans | 6.0.0 | Font |
| @fontsource/ibm-plex-mono | 6.0.0 | Font |
| vite | 8.3.8 | Building the screens |
| vitest | 5.1.1 | Frontend tests |
| eslint | 10.15.0 | Linting |
| prettier | 3.10.1 | Formatting |

`package.json` pins every frontend package to an exact version.

## Tools in the Docker image

| Tool | Version |
| --- | --- |
| Go | 1.26.12 |
| Node.js | 26, latest patch when the image is built |
| Bun | 1.4.5 |
| wails3 | 3.1.0 |
| NSIS | The version in Debian trixie, not pinned |

## Making test files

| Tool | Version |
| --- | --- |
| .NET SDK | 9.0, latest patch |
| PstBuilder | 1.3.0 |
| MsgKit | 3.0.6 |

## Needed on the user's computer

Windows 11, 64-bit, with the WebView2 runtime and Microsoft Edge that come with it. Edge is used only to make PDFs.

## Go modules in go.mod

| Module | Version | Direct |
| --- | --- | --- |
| github.com/nlink-jp/mailparse | v0.3.1 | yes |
| github.com/wailsapp/wails/v3 | v3.1.0 | yes |
| golang.org/x/net | v0.62.0 | yes |
| golang.org/x/sys | v0.49.0 | yes |
| golang.org/x/term | v0.47.0 | yes |
| golang.org/x/text | v0.45.0 | yes |
| modernc.org/sqlite | v1.64.0 | yes |
| github.com/coder/websocket | v1.8.14 | no |
| github.com/dustin/go-humanize | v1.1.0 | no |
| github.com/ebitengine/purego | v0.11.1 | no |
| github.com/go-ole/go-ole | v1.3.0 | no |
| github.com/godbus/dbus/v5 | v5.2.2 | no |
| github.com/google/uuid | v1.6.0 | no |
| github.com/mattn/go-isatty | v0.0.24 | no |
| github.com/ncruces/go-strftime | v1.1.0 | no |
| github.com/remyoudompheng/bigfft | v0.0.0-20230129092748-24d4a6f8daec | no |
| modernc.org/libc | v1.80.1 | no |
| modernc.org/mathutil | v1.7.1 | no |
| modernc.org/memory | v1.12.1 | no |
