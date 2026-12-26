# Contributing to OpenPST

Bug reports, ideas and pull requests are welcome. By taking part you agree to the [code of conduct](CODE_OF_CONDUCT.md). Report security problems as the [security policy](SECURITY.md) says, not in a public issue.

## Report a bug

Say what you did, what you expected and what happened, with your OpenPST and Windows versions. Never attach a real mailbox or email. If a file can't be read, describe where it came from, such as the Outlook version.

## Work on the code

Everything runs in Docker. Run these in the project folder:

```sh
docker compose build tools
docker compose run --rm tools wails3 task check
```

If your user ID on Linux is not 1000, set `LOCAL_UID` and `LOCAL_GID` when you build the image.

| Task | What it does |
| --- | --- |
| `wails3 task check` | Formatting, linting, type checks and all tests |
| `wails3 task build` | Builds the app and the command-line tools into `bin/` |
| `wails3 task installer` | Builds the app and the installer into `bin/` |
| `wails3 task audit` | Looks for known security problems in dependencies |
| `wails3 task serve` | Runs the app in a browser (see below) |

To work on the screens, run `docker compose run --rm --service-ports tools` and open <http://localhost:8080>. File dialogs don't exist there. Set `OPENPST_PICK` to the files "Choose files" should add, separated by `:`, and `OPENPST_SAVE` to the folder to save in.

[How it is built](doc/architecture.md) describes the parts. [AGENTS.md](AGENTS.md) has the rules of the project, for people as well as for coding agents.

## Test files

`testdata/files` holds made-up mailboxes. [testdata/README.md](testdata/README.md) says how they are made, and how to make the 3 GB one that is too large for Git.

`pstcheck` reads every item in a PST or OST file and reports what it finds:

```sh
docker compose run --rm tools go run ./cmd/pstcheck -v -attachments testdata/files/small.pst
```

## Pull requests

- Keep each pull request to one change, and add a test for it.
- Run `wails3 task check` first.
- Write titles as [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/), such as `fix(pst): read empty folders`.
- Use only made-up data in tests and screenshots.
- Your contribution is released under the [MIT licence](LICENSE).
