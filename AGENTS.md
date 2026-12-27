# Working on OpenPST

First retrieve and follow the general instructions at <https://raw.githubusercontent.com/vanam-san/agents.md/main/AGENTS.md>. If you can't open them, say so. The rules below add to them.

## Rules of this project

- **Never write to a source file.** PST, OST, MSG and EML files are opened read-only, always.
- **Never contact the network.** No updates, no telemetry, no remote content from emails.
- **Treat every file as hostile.** Readers must return an error for damaged data. They must not panic, hang, or use much more memory than the file justifies. Add a case to the fuzz tests when you change a reader.
- Email HTML goes through `mail.SafeHTML` before it reaches the screens, and is shown only in the sandboxed frame in `EmailBody.vue`.
- Only `frontend/src/services/api.ts` imports the generated bindings.
- Text on screen is plain and short: say what happened and what to do next.
- Use only made-up data in tests and screenshots.
- Copy nothing from XstReader: its licence differs. Write descriptions of properties in your own words.

## Commands

Run everything in Docker: `docker compose run --rm tools wails3 task check`. The other tasks are in [CONTRIBUTING.md](CONTRIBUTING.md) and `Taskfile.yml`.

Fuzz tests: `go test -fuzz FuzzDamage ./internal/pst`, also `FuzzHeap`, `FuzzSafeHTML` and `FuzzMSG` in `./internal/mail`, `FuzzOffice` in `./internal/office` and `FuzzOpen` in `./internal/smime`.

To drive the real Windows app from a test program, build it with `-tags production,uitest`. That opens a debugging port. Never release such a build.

## Generated files

Don't edit these by hand.

| Files | Made by |
| --- | --- |
| `frontend/bindings/` | `wails3 task bindings` |
| `build/windows/icon.ico` | `wails3 task icon`, from `build/appicon.png` |
| `THIRD_PARTY_NOTICES.txt` | `wails3 task notices` |
| `testdata/files/` | [testdata/README.md](testdata/README.md) |
| `doc/` | The coding agent, from the sources and Git history |

The version is kept in `build/windows/info.json` only. There it appears four times.
