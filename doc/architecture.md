# Architecture

OpenPST is one Windows program. Go code reads the files and keeps the index. The screens are a Vue app shown in the WebView2 that comes with Windows 11. [Wails](https://v3.wails.io) connects the two.

```mermaid
flowchart TB
    subgraph screens["Screens (frontend/src)"]
        views["views and components"] --> composables["composables: useApp, useSearch, useBrowse,<br/>useTabs, useExport"]
        composables --> api["services/api.ts"]
    end

    subgraph go["Go"]
        main["main.go, desktop.go<br/>window, dialogs, files opened from Windows"]
        app["internal/app<br/>what the screens can ask for"]
        ingest["internal/ingest<br/>queue, pause and resume"]
        index["internal/index<br/>search"]
        mail["internal/mail<br/>one email, safe HTML"]
        smime["internal/smime<br/>signed and encrypted emails"]
        export["internal/export<br/>many items at once"]
        disk["internal/disk<br/>saving and opening files"]
        msg["internal/msg<br/>reading and writing MSG files"]
        pst["internal/pst<br/>PST and OST format"]
        office["internal/office<br/>Word and Excel text"]
        drive["internal/drive<br/>SSD or mechanical"]
        tool["cmd/openpst-export<br/>command line"]
    end

    api -- "generated bindings" --> app
    api -- "GET /attachment" --> app
    app -- "state and export events" --> api
    main --> app
    app --> ingest & index & mail & office & drive
    app --> pst & smime & export & disk
    tool --> export
    export --> mail & pst & smime & disk
    ingest --> index & mail & pst & smime & drive
    smime --> mail
    smime -- "certificates" --> windows["Windows certificate store"]
    mail --> pst & msg
    msg --> pst
    index --> db[("openpst-index.db<br/>SQLite FTS5")]
    pst --> files[/"PST and OST files, read-only"/]
    mail --> single[/"MSG and EML files, read-only"/]
    app -- "export PDF" --> edge["Microsoft Edge, no window"]
```

## How it works

**Reading.** `internal/pst` follows Microsoft's published PST format, for both the old ANSI and the newer Unicode files. OST files use the same format; those of Outlook 2013 and later have larger pages and compressed blocks. It checks the checksum of every block. A block with a wrong checksum is still used, and the email is marked as damaged.

**MSG files.** `internal/msg` reads every property in a MSG file and hands them to `internal/pst` as a message in memory. From there on a MSG file and an item in a data file go through the same code, so both show the same kinds, details and properties. A file that can't be read this way goes to mailparse.

**Indexing.** Files on the same drive are read one at a time, because a mechanical drive is slow at jumping around. Files on different drives are read at the same time. Emails are written in batches, and each batch saves the position in the same transaction. After a pause or crash, indexing continues from the last batch, and files that were partly read continue when the app opens. A file being removed or updated is held, so the queue can't start it again until that is done. When the app opens, it also deletes emails whose file is no longer in the list.

**Where the index is.** `internal/app/place.go` picks the `index` folder next to an installed app. It picks `%LOCALAPPDATA%\OpenPST` instead when the app isn't installed, is outside the user's own folder or can't write there, or when `%LOCALAPPDATA%\OpenPST` already holds an index. The choice is saved in the settings. The uninstaller runs `OpenPST.exe --delete-index` before it deletes the app, because only the app knows where the user keeps the index. That deletes the index files by name and nothing else. The uninstaller keeps `settings.json` if that fails.

**Searching.** The full-text table holds words but not the text itself, so a body can't be read back from it as sentences. Dates, files and folders are also kept in memory in date order. That gives an exact count and quick sorting for a million emails. The screens ask for 50 rows at a time.

**Browsing.** The Folders screen reads a file directly, without the index. Go keeps the list of the folder that was opened last, sorts and filters it, and sends 50 rows at a time. Every open item has a key that says where it is: its file, its number in the file, and the attachment numbers that lead to an email inside an email. So it can be read again at any time, also after its file was closed to free memory.

**Signed and encrypted emails.** Windows checks signatures and decrypts, with the certificates in the user's account and without asking the internet. The index gets only what is readable without a key.

**Exporting.** The app and the command-line tool share one exporter. It never replaces a file, goes on after a damaged item, and reports what went wrong.

**Protecting your files.** Every save to a name the user chose first asks `internal/app/guard.go`, which refuses data files, indexed files and emails that are open. It compares the files themselves, not only their names.

**Showing an email.** Go removes scripts, forms, remote content and anything else active from the HTML. The rest is shown in a frame that can't run scripts, under a policy that lets it load nothing. The web view itself is also set up to find no internet address. Links open only after the user says yes.

**Attachments.** The web view receives only PDF files and pictures as files, with a type chosen by OpenPST. Everything else is sent as text or as parsed tables and paragraphs.
