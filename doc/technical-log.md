# Technical log

The history is complete.

## Version 1.0.0

Sets the version to 1.0.0 in `build/windows/`, shortens `README.md`, and adds `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md` and `SECURITY.md` (status A). Changes `AGENTS.md`, `doc/` and `.github/workflows/check.yml` to match. The commit ID is added on the next refresh, because it is assigned after this is written.

## `78b1416` feat: add OpenPST, an offline reader for Outlook email files

The first version of the app. All files are new (status A).

| Path | What it is |
| --- | --- |
| `main.go`, `desktop*.go`, `uitest_*.go` | Program start, window, and the connection to Windows |
| `internal/` | Reading, indexing, searching, browsing, previews, signatures and export |
| `frontend/` | The screens |
| `cmd/pstcheck/` | Command that checks a PST or OST file |
| `cmd/openpst-export/` | Command that exports from a PST or OST file |
| `tools/notices/` | Collects the licences |
| `testdata/` | Test files, and the programs that make them |
| `build/`, `Taskfile.yml`, `docker/`, `compose.yml`, `.github/` | Building, checking and packaging |
| `README.md`, `AGENTS.md`, `docs/`, `doc/` | Documentation |
