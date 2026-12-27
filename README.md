# OpenPST

[![Check](https://github.com/vanam-san/openpst/actions/workflows/check.yml/badge.svg)](https://github.com/vanam-san/openpst/actions/workflows/check.yml) [![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue.svg)](LICENSE)

Search and read Outlook PST and OST files on Windows 11, without Outlook. OpenPST also opens single MSG and EML files. It works offline and never changes your files.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="testdata/screenshots/browse-dark.png">
  <img alt="Browsing the folders of a PST file in OpenPST" src="testdata/screenshots/browse-light.png">
</picture>

| Search many files at once | Preview attachments |
| --- | --- |
| ![Search results with an email open](testdata/screenshots/search-light.png) | ![A PDF attachment in the preview](testdata/screenshots/attachment-light.png) |
| **Export an email, a folder or a whole file** | **Dark mode** |
| ![The export window](testdata/screenshots/export-light.png) | ![Search in dark mode](testdata/screenshots/search-dark.png) |

## Features

- **Search** subjects, message text, people, dates and attachment names across all your files.
- **Browse** folders as in Outlook, with emails, contacts, calendar items, tasks and notes.
- **Read** emails inside emails in tabs, signed emails, and encrypted ones if their certificate is on your PC.
- **Preview** PDF, picture, text, Word and Excel attachments.
- **Inspect** everything stored with an item, with an explanation of each property.
- **Save** emails as EML, MSG, HTML or plain text, one at a time or a whole folder. Single emails can also be printed or saved as PDF.
- **Stay private:** no internet access, and remote images and scripts in emails are blocked.

## Install

1. Download `OpenPST_1.1.1_x64-setup.exe` from [Releases](https://github.com/vanam-san/openpst/releases).
2. Run it. You don't need administrator rights. The installer is not signed, so Windows SmartScreen warns about it: select **More info**, then **Run anyway**.

OpenPST needs 64-bit Windows 11.

## Use

1. Drop your files on the window.
2. Select **Index files** to search them, or **Browse** to look through the folders right away.

The [guide](docs/guide.md) explains the rest, including what OpenPST [can't do](docs/guide.md#limits). There is also a command-line exporter, `openpst-export.exe`, in the folder where OpenPST is installed.

## Build

You need Docker, and nothing else:

```sh
docker compose build tools
docker compose run --rm tools wails3 task installer
```

The installer is then in `bin/`. [CONTRIBUTING.md](CONTRIBUTING.md) has the other commands.

## Help and contributing

Report bugs and ideas in [Issues](https://github.com/vanam-san/openpst/issues). Never attach a real mailbox. Please read the [contributing guide](CONTRIBUTING.md), the [code of conduct](CODE_OF_CONDUCT.md) and the [security policy](SECURITY.md).

## Credits

- [XstReader](https://github.com/iluvadev/XstReader) inspired the browsing, property and export features. OpenPST is an independent successor: it was written from scratch, contains none of XstReader's code, and is not connected to its authors.
- [libpff](https://github.com/libyal/libpff) documents the OST format.
- [go-pst](https://github.com/mooijtech/go-pst) and [java-libpst](https://github.com/rjohnsondev/java-libpst) provide two [sample files](testdata/samples/README.md) for the tests.
- [Wails](https://wails.io), [Vue](https://vuejs.org), [SQLite](https://sqlite.org) through [modernc.org/sqlite](https://gitlab.com/cznic/sqlite), [mailparse](https://github.com/nlink-jp/mailparse), [PDF.js](https://mozilla.github.io/pdf.js/), [Reka UI](https://reka-ui.com), [Lucide](https://lucide.dev) and [IBM Plex](https://github.com/IBM/plex) are part of the app. [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt) lists every included component with its licence.

Outlook and Windows are trademarks of Microsoft. OpenPST is not connected to Microsoft, or to the Qualcomm phone tool that is also called OpenPST.

## Licence

[MIT](LICENSE)
