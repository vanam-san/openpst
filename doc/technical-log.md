# Technical log

The history is complete.

## Version 1.2.0 (not committed yet)

Sets the version to 1.2.0. The commit ID is added on the next refresh, because it is assigned after this is written.

| Path | Status |
| --- | --- |
| `build/windows/info.json`, `installer.nsi`, `openpst.manifest` | M |
| `README.md`, `doc/releases.md`, `doc/technical-log.md` | M |

## Keep the index with the app and delete it on uninstall (not committed yet)

A new index goes in the installation folder if that is inside the user's own folder and can be written to, otherwise in `%LOCALAPPDATA%\OpenPST`. OpenPST asks for the folder before the first file is indexed. The uninstaller now deletes the index and settings by default, also in a silent uninstall and also when the user moved the index. If the index can't be deleted, `settings.json` stays, because it names the folder. Before, deleting was an optional box that missed a moved index. Moving the index now takes everything along, also from a full drive, where emails could be lost before. The screens change theme without grey buttons, the window opens in the saved theme, and the focus outline is clearer in light mode.

| Path | Status | What changed |
| --- | --- | --- |
| `internal/app/place.go`, `place_test.go` | A | Picks the default folder; deletes the index |
| `internal/app/service.go`, `settings.go`, `main.go` | M | Saves the index folder; moving the index leaves nothing behind; `--delete-index`; opens in the saved theme |
| `build/windows/installer.nsi` | M | Deletes the index and settings unless the user keeps them |
| `frontend/src/components/app/IndexFolderDialog.vue` | A | Asks for the index folder |
| `frontend/src/views/FilesView.vue`, `IndexingView.vue`, `views.test.ts` | M | Shows the index folder; same header on both screens |
| `frontend/src/App.vue`, `style.css`, `useTheme.ts`, `EmailBody.vue`, `DialogOverlay.vue` | M | Themes |
| `docs/guide.md`, `doc/architecture.md`, `doc/technical-log.md`, `testdata/screenshots/` | M | Documentation |

## `1833764` chore(release): v1.1.1

Sets the version to 1.1.1.

| Path | Status |
| --- | --- |
| `build/windows/info.json`, `installer.nsi`, `openpst.manifest` | M |
| `README.md`, `doc/releases.md`, `doc/technical-log.md` | M |

## `54d46ff` fix(ingest): stop indexing from getting stuck

Removing a file while it was being indexed no longer leaves its old job running, which kept the drive busy and left emails in the index. Partly indexed files carry on when the app opens, files added later start by themselves, and the progress screen shows **Preparing** while a file is opened or its old emails are cleared.

| Path | Status | What changed |
| --- | --- | --- |
| `internal/ingest/ingest.go`, `ingest_test.go` | M | Holds files being removed or updated; `Resume`; starts files added later |
| `internal/index/index.go`, `index_test.go` | M | `Reset`; `ClearLeftovers` deletes emails of files no longer in the list |
| `internal/app/service.go`, `app_test.go` | M | Carries on and deletes leftovers when the app opens |
| `frontend/src/views/IndexingView.vue`, `views.test.ts` | M | **Preparing** |
| `docs/guide.md`, `doc/architecture.md`, `doc/technical-log.md` | M | Documentation |

## `d1cae6c` docs: record version 1.1.0

Records the release date and the commit ID of version 1.1.0.

| Path | Status |
| --- | --- |
| `doc/releases.md`, `doc/technical-log.md` | M |

## `79b47da` chore(release): v1.1.0

Reads MSG files in full, protects source files from being saved over, reports more damage, opens `winmail.dat`, keeps attachment dates, lists Cc, saves plain text, prints whole emails, and names releases `OpenPST_<version>_x64-setup.exe` with `SHA256SUMS.txt`.

| Path | Status | What changed |
| --- | --- | --- |
| `internal/msg/read.go` | A | Reads the properties, recipients and attachments of MSG files |
| `internal/pst/stored.go` | A | Messages held in memory, for MSG files |
| `internal/pst/ltp.go`, `names.go`, `props.go`, `store.go` | M | Share their code with `stored.go`; Cc in lists; attachment dates |
| `internal/mail/readmsg.go`, `readmsg_test.go` | A | Emails from MSG files; tests, and the fuzz test `FuzzMSG` |
| `internal/mail/notices.go`, `text.go` | A | Notices about the sender; plain text copies |
| `internal/mail/html.go`, `mail.go`, `page.go` | M | Faster cleaning of style sheets; more damage reported; rules for printing |
| `internal/app/guard.go`, `guard_test.go` | A | Refuses to save over mailboxes and open emails |
| `internal/app/app_test.go`, `browse.go`, `email.go`, `library.go` | M | Cc, `winmail.dat`, notices, dates, plain text |
| `internal/index/index.go`, `index_test.go` | M | Marks MSG files of older indexes as needing an update, once |
| `internal/disk/disk.go`, `internal/export/`, `cmd/openpst-export/main.go` | M | Dates of saved files; plain text |
| `frontend/src/components/app/RowMenu.vue`, `frontend/src/lib/formats.ts` | A | Right-click menu; the list of formats |
| `frontend/src/` (other files) | M | **Save as**, **Print**, shortcuts, Cc column, notices, **Update all** |
| `build/windows/`, `Taskfile.yml`, `.github/workflows/check.yml` | M | Version 1.1.0, file names, checksums |
| `README.md`, `AGENTS.md`, `docs/`, `doc/`, `.gitignore` | M | Documentation; test data and private files that stay out of Git |

## `5a70958` docs: prepare version 1.0.0

Sets the version to 1.0.0 and adds the documents for contributors.

| Path | Status |
| --- | --- |
| `CODE_OF_CONDUCT.md`, `CONTRIBUTING.md`, `SECURITY.md` | A |
| `.github/workflows/check.yml`, `AGENTS.md`, `README.md` | M |
| `build/windows/info.json`, `installer.nsi`, `openpst.manifest` | M |
| `doc/releases.md`, `doc/technical-log.md` | M |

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
