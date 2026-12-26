# OpenPST

Search and read Outlook PST and OST files on Windows 11, without Outlook. OpenPST also opens single MSG and EML files.

- Searches many files at once: subject, message text, attachment names, sender, recipient and date.
- Shows the folders of a file as Outlook does, with emails, contacts, calendar items, tasks and notes.
- Works offline. It never contacts the internet, and it only ever reads your files.
- Blocks remote images and scripts in emails, and asks before opening a link.
- Previews PDF files, pictures, text, Excel and Word attachments, and opens emails inside emails in tabs.
- Checks signed emails, and reads encrypted ones if their certificate is on your PC.
- Shows everything stored with a folder, email, attachment or recipient, and explains what it means.
- Exports one email, a folder or a whole file as HTML, EML, MSG or CSV. Single emails can also be printed or saved as PDF.

![Browsing folders in OpenPST](testdata/screenshots/browse-light.png)

[How to use OpenPST](docs/guide.md) · [Releases](doc/releases.md) · [How it is built](doc/architecture.md)

## Status

Version 0.1.0 has been built and tested on one Windows 11 computer. It has not been released, and the installer is not signed, so Windows SmartScreen will warn about it. The [guide](docs/guide.md#limits) lists what it can't do.

## Build it

You need Docker. Nothing else is installed on your computer. Run these in the project folder:

```sh
docker compose build tools
docker compose run --rm tools wails3 task installer
```

This makes `bin/OpenPST.exe`, `bin/openpst-export.exe` and `bin/OpenPST-0.1.0-setup.exe`.

| Task | What it does |
| --- | --- |
| `wails3 task check` | Formatting, linting, type checks and all tests |
| `wails3 task build` | Builds the app and the command-line tools, without the installer |
| `wails3 task installer` | Builds the app and the installer |
| `wails3 task audit` | Looks for known security problems in dependencies |
| `wails3 task serve` | Runs the app in a browser (see below) |

To work on the screens, run `docker compose run --rm --service-ports tools` and open <http://localhost:8080>. File dialogs don't exist there. Set `OPENPST_PICK` to the files "Choose files" should add, separated by `:`, and `OPENPST_SAVE` to the folder to save in.

If your user ID on Linux is not 1000, set `LOCAL_UID` and `LOCAL_GID` when you build the image.

## Test files

`testdata/files` holds made-up mailboxes. [testdata/README.md](testdata/README.md) says how they are made, and how to make the 3 GB one that is too large for Git.

`pstcheck` reads every item in a PST or OST file and reports what it finds:

```sh
docker compose run --rm tools go run ./cmd/pstcheck -v -attachments testdata/files/small.pst
```

## Thanks

OpenPST does what [XstReader](https://github.com/iluvadev/XstReader) does and adds search over many files. It is an independent successor: it was written from scratch, contains none of XstReader's code, and is not connected to its authors. Facts about the OST format come from the documentation of [libpff](https://github.com/libyal/libpff).

## Licence

[MIT](LICENSE). The licences of included software are in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt).
