# Release log

## 1.2.0 (2026-12-28)

Uninstalling now deletes the search index and settings unless you clear the box, also when you moved the index. New indexes go in the folder where OpenPST is installed, and OpenPST asks for the folder before the first file is indexed. Moving the index off a full drive no longer breaks it. Changing the theme no longer flashes grey, the window opens in the saved theme, and the focus outline is clearer in light mode.

## 1.1.1 (2026-12-27)

Fixes indexing that got stuck when a file was removed while it was being indexed and then added again. Emails of removed files that earlier versions left in the index are deleted when the app opens. Partly indexed files carry on by themselves, and so do files added after indexing has started. The progress screen says **Preparing** while a file is opened.

## 1.1.0 (2026-12-27)

Reads everything stored in MSG files, so contacts, calendar items, tasks and notes in them are recognised. Opens `winmail.dat`, keeps the dates of attachments, adds a Cc column, saves emails as plain text, and has clearer **Save as** and **Print** buttons, shortcuts and right-click menus. Prints wide and long emails in full. Never saves over a file it has open, and reports more kinds of damage.

## 1.0.0 (2026-12-26)

The first release. It searches PST, OST, MSG and EML files, browses folders, and shows emails, contacts, calendar items, tasks and notes. It opens signed and encrypted emails, previews attachments, lists item properties, and prints. It exports to HTML, EML, MSG, PDF and CSV, also from the command line.
