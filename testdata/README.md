# Test files

Everything in `files` is made up. The people and companies don't exist.

| File | What it is |
| --- | --- |
| `small.pst` | 200 emails, 147 attachments. `small.json` lists what must be in it. |
| `large.pst` | 100,000 emails, 3 GB. Not in Git; make it as shown below. |
| `protected.pst` | `small.pst` with a password. The password is a constant in `variants/main.go`. |
| `damaged.pst` | `small.pst` with one damaged email |
| `contract-renewal.msg` | An Outlook message with a PDF and an Excel file |
| `site-visit-notes.eml`, `plain.eml` | Ordinary emails |
| `hostile.eml` | An email that tries to run scripts and load remote content |
| `pier-inspection.eml` | An email inside an email inside an email. Written by hand. |

`samples` holds files that other projects made with Outlook. `screenshots` shows the app with these files.

`smime` holds signed and encrypted emails and the made-up certificate they use. `smime/make.sh` makes them again. The certificate's password is in that script.

There is no OST file here. The tests turn `small.pst` into the newer OST format in memory. To also test a real one, set `OPENPST_OST` to its path and run `go test -run OST ./internal/pst`.

`generator` makes the first two and the single emails, with [PstBuilder](https://www.nuget.org/packages/PstBuilder) and [MsgKit](https://www.nuget.org/packages/MsgKit). `variants` makes the protected and damaged copies. In the project folder:

```sh
docker run --rm -v "$PWD/testdata:/work" -w /work/generator mcr.microsoft.com/dotnet/sdk:9.0 dotnet run -c Release --artifacts-path /tmp/obj -- /work/files large
docker compose run --rm tools go run ./testdata/variants testdata/files
```

Replace `large` with `small` or `single` for the other files.

Two slow tests are off by default:

```sh
docker compose run --rm -e OPENPST_LARGE=/work/testdata/files/large.pst tools go test -run PauseResume -v ./internal/ingest
docker compose run --rm -e OPENPST_MILLION=/tmp/million tools go test -run Million -v ./internal/index
```
