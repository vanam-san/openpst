# Using OpenPST

## Add files

Drop PST, OST, MSG and EML files on the window, or select **Choose files**. You can also drop a folder: OpenPST adds every email file inside it.

If a PST has a password, OpenPST asks for it. OST files have no password of their own. You can skip the file and unlock it later. OpenPST doesn't store the password and can't recover a lost one. Once a file is unlocked and indexed it stays searchable, so anyone who can use your Windows account can search it.

Select **Index files** to make the files searchable. The first time, OpenPST shows the folder for the search index and lets you choose another. You can move the index later with **Change** on the **Files** screen. You can search each file as soon as it is ready. You can pause, or close OpenPST. The next time you open it, files that were partly indexed carry on by themselves. Files you add after indexing has started are indexed too, unless you paused it. To look through the folders of a file you don't need an index: select **Browse** beside it.

## Search

Type in the search box. Results appear as you type.

| You type | You find |
| --- | --- |
| `renew contract` | Emails with words starting with "renew" and "contract", in any order |
| `"service agreement"` | Exactly these words, next to each other |
| `renewal -draft` | Emails with "renewal" but without "draft" |

If your files also hold contacts, calendar items, tasks or notes, search finds them too. Use the list above the results to see only one kind.

Capital letters and accents make no difference. Use the buttons beside the search box for the sender or recipient, the dates, and attachments. On the left, choose which files to search. The arrow beside a file shows its folders; select one to search only that folder and the folders inside it.

| Key | What it does |
| --- | --- |
| Ctrl+F | Goes to the search box |
| Down, from the search box | Opens the first result |
| Up, Down, Page Up, Page Down, Home, End | Moves through the results |
| Esc | Clears the search, or closes an attachment |

## Browse folders

**Folders** shows one file the way Outlook does: its folders, the items in a folder, and the item you select. Choose the file at the top.

- The numbers beside a folder are its unread items, in a coloured circle, and all its items.
- **Show hidden folders** adds the folders that Outlook keeps for itself.
- Select a column title to sort by it. Select it again to turn the order around. The Cc column is hidden when there is little room.
- **Filter this folder** shows only items whose subject, sender or recipients (To and Cc) hold your words.
- Right-click an item to print it or save it. This also works in search results.
- **Layout** puts the email below the list, or beside it in three columns.
- **Information** shows everything stored with the selected folder or item. Select a line to read what it means. **CSV** saves it all as a table.

In a damaged file, a folder's list can miss items that are still in the file. Search and an export of the whole file find those too.

Drag the lines between the parts to resize them. OpenPST remembers your layout.

## Read an email

**Recipients** lists everyone in the email, with the sender. **Headers** shows the technical headers. **Properties** shows everything else Outlook saved with the email, with an explanation of each line. A notice tells you when remote images or scripts were blocked. There is no way to load them, because loading a remote image tells the sender that you opened the email.

If an email is attached to the email, select **Open** to read it in a tab of its own. **Outermost message** goes back to the first one. This also works for `winmail.dat`, a file in which some Outlook emails arrive packed. **Save** still gives you that file as it was.

If part of a file is damaged, OpenPST shows what it can still read and marks the email.

A grey line above the text points out when an email has more than one From line, or when the sender shown is not the one in its headers. That can be harmless. Look at **Headers** to decide for yourself.

### Signed and encrypted emails

OpenPST tells you who signed an email, and warns you if the email was changed after that or if this PC doesn't trust the certificate. It doesn't ask the internet whether a certificate was withdrawn.

An encrypted email opens if its certificate, with the private key, is installed in your Windows account. Windows may ask you to allow it. Search finds only the subject and people of encrypted emails, because their text is never saved in the index.

## Save and export

**Preview** shows an attachment inside OpenPST without starting another app. **Save** and **Save all** write attachments to your disk. Windows treats them like downloads and warns before running a program. A saved file keeps its date, if the email has one for it.

The **…** button beside an attachment has more:

- **Open in its app** and **Open with** open a copy in another app. Changes to the copy are lost. OpenPST refuses files that can run programs; save them if you are sure they are safe.
- **Properties** shows everything stored with the attachment.

**Show hidden** lists attachments that Outlook doesn't show, such as pictures that are part of the text.

**Save as** (Ctrl+S) saves an email as:

| Format | Good for |
| --- | --- |
| EML | Other email apps |
| MSG | Outlook |
| Web page (HTML) | Reading in any browser. Everything is in one file. |
| PDF | Keeping or sending a copy. This uses the Microsoft Edge that comes with Windows. |
| Plain text (TXT) | Reading anywhere. It starts with the subject, people, date and attachment names. |
| Only the message text | The text exactly as it was stored: HTML, rich text or plain text |
| Table of all properties (CSV) | A spreadsheet |

OpenPST never saves over a mailbox or an email file that is open in it.

**Print** (Ctrl+P) prints the whole email, also the parts you have to scroll to on screen. To make a PDF this way, choose **Microsoft Print to PDF** as the printer. Wide tables are made to fit the page; for very wide ones, choose landscape in the print window.

### Export a folder or a whole file

On the **Folders** screen, select **Export**, then **This folder** or **The whole file**. You can save the emails, only the attachments, or a table of all properties. The file names follow a pattern such as `{date} {time} {subject}`; an example shows what it makes. You can keep working while the export runs. Files that are already in the folder are never replaced.

At the end OpenPST lists the items it had trouble with.

### Export from the command line

`openpst-export.exe` is in the folder where OpenPST is installed, `%LOCALAPPDATA%\Programs\OpenPST` unless you chose another:

```powershell
openpst-export folders mail.pst
openpst-export -format eml -folder Inbox/Projects -to C:\Export emails mail.pst
openpst-export -to C:\Export attachments mail.pst
```

Run it without anything after it to see all options.

## When files change

OpenPST checks your files when it starts.

- **Moved or disconnected**: connect the drive and select **Try again**, or select **Find file** if you moved it.
- **Changed since it was indexed**: select **Update** to index it again. Until then you search the older contents. OST files change whenever Outlook runs, so close Outlook first. After updating from an older OpenPST, this also makes contacts, calendar items, tasks and notes searchable.
- **Needs an update**: this OpenPST finds more in the file than the one that indexed it. Search still works. Select **Update**, or **Update all** for several files.

## Your data

OpenPST keeps these files, and nothing else:

| What | Where |
| --- | --- |
| Search index | The `index` folder where OpenPST is installed, unless you choose another. It is `%LOCALAPPDATA%\OpenPST` if OpenPST can't write to that folder, or if you installed it outside your own user folder, where other people who use the PC could read the index. An index made by version 1.1.1 or earlier stays where it is |
| Web view files | `%LOCALAPPDATA%\OpenPST\webview` |
| Settings | `%APPDATA%\OpenPST\settings.json` |
| Attachments you opened in another app | `%TEMP%`, until you close OpenPST |

If you start a new index because the old one can't be opened, the old one stays beside it under another name. It is deleted together with the index when you uninstall. If you choose another folder while the index can't be opened, OpenPST leaves the old index where it is and tells you, so you can delete it yourself.

**The index is not encrypted.** It holds subjects, names, the first lines of each email, and the words in every email. Keep it as private as the PST files. An index on an SSD is much faster than one on a mechanical drive.

Uninstalling removes the app, the index and the settings, also when you moved the index. To keep the index and settings for next time, clear **Search index and settings** in the uninstaller. If the index can't be deleted, for example because its drive isn't connected, the uninstaller says so and keeps `settings.json`, which names the folder. A silent uninstall shows no message, but keeps that file too. Installing a new version over the old one keeps everything. Your PST, OST, MSG and EML files are never touched.

## Open MSG and EML files with OpenPST

The installer adds OpenPST to **Open with**. To always use it, right-click a file, then select **Open with**, **Choose another app**, **OpenPST** and **Always**.

## Limits

- MSG files from an export were checked with Windows and with OpenPST, but not with Outlook itself.
- Search doesn't look inside attachments, only at their names. In one email it covers the first million characters.
- Old Office formats (DOC, XLS, PPT) and PowerPoint have no preview. Word and Excel previews show the text and tables, not the layout.
- Files protected by Microsoft Purview (IRM) and emails encrypted with PGP can't be read.
- Repeating calendar items show their first date and how they repeat, not every date.
