// Writes made-up PST, MSG and EML files for testing OpenPST.
// Usage: Generator <output folder> [small] [large] [single]
// All people, companies and messages are invented; addresses use reserved .example domains.
using System.IO.Compression;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using PstBuilder.Messaging;

if (args.Length < 1) { Console.Error.WriteLine("usage: Generator <output folder> [small] [large] [single]"); return 2; }
var outDir = args[0];
var want = args.Skip(1).ToHashSet();
if (want.Count == 0) want = ["small", "large", "single"];
Directory.CreateDirectory(outDir);
if (want.Contains("small")) Mailbox.Write(Path.Combine(outDir, "small.pst"), 200, large: false);
if (want.Contains("large")) Mailbox.Write(Path.Combine(outDir, "large.pst"), 100_000, large: true);
if (want.Contains("single")) Singles.Write(outDir);
return 0;

record AttachmentInfo(string Name, long Size, string Sha256);
record EmailInfo(string Folder, string Subject, string From, DateTime Sent, bool Html, AttachmentInfo[] Attachments);

static class People
{
    public static readonly (string Name, string Email)[] All =
    [
        ("Priya Nair", "priya@northgate.example"), ("Tom Reyes", "tom@harrow.example"),
        ("Lena Fischer", "lena@fischer-partner.example"), ("Sam Okoro", "sam@okoro.example"),
        ("Zoë Åkesson", "zoe@akesson.example"), ("田中 美咲", "misaki@tanaka.example"),
        ("Accounts", "accounts@harrow.example"), ("Ana Sousa", "ana@sousa.example"),
    ];
}

static class Mailbox
{
    static readonly string[] Folders =
        ["Inbox", "Inbox/Contracts", "Inbox/Contracts/2022", "Sent Items", "Archive/2019", "Archive/2020", "Projects/Harbour office"];
    static readonly string[] Topics =
        ["Contract renewal", "Invoice", "Site visit notes", "Insurance dates", "Support plan", "Meeting agenda", "Delivery schedule", "Quarterly budget"];
    static readonly string[] Words =
        ("the draft terms are attached please read section two closely and send your comments before friday " +
         "we moved the delivery to monday because the harbour office is closed the new invoice includes the licence " +
         "and support hours for next year thank you for checking the figures again").Split(' ');

    public static void Write(string path, int count, bool large)
    {
        File.Delete(path);
        var rnd = new Random(20261226);
        var start = new DateTime(2019, 1, 7, 8, 0, 0, DateTimeKind.Utc);
        var list = new List<EmailInfo>();
        var perFolder = new SortedDictionary<string, int>();
        long attachments = 0;
        using (var session = PstExportSession.Create(path, large ? "Large test mailbox" : "Small test mailbox", queueCapacity: 64))
        {
            for (var i = 0; i < count; i++)
            {
                var folder = Folders[i % Folders.Length];
                var from = People.All[rnd.Next(People.All.Length)];
                var to = People.All[(Array.IndexOf(People.All, from) + 1 + rnd.Next(People.All.Length - 1)) % People.All.Length];
                var topic = Topics[rnd.Next(Topics.Length)];
                var subject = $"{topic} {i + 1:D6}";
                if (i == 7) subject = "Übersicht für Zoë: naïve café 日本語 " + $"{i + 1:D6}";
                var sent = start.AddMinutes((large ? 25L : 11_000L) * i);
                var text = Text(rnd, large ? 120 : 60);
                // One word per email that appears nowhere else, so searches can be checked exactly.
                text += $"\r\n\r\nReference token{i + 1:D6}x\r\n\r\nThanks,\r\n{from.Name}";
                if (i == 11) text = string.Concat(Enumerable.Repeat(text + "\r\n", 200)); // a body larger than one block
                var html = i % 2 == 0;
                var msg = new MessageItem
                {
                    Subject = subject, Body = text, SenderName = from.Name, SenderEmail = from.Email, DisplayTo = to.Name,
                    DeliveryTimeUtc = sent, SubmitTimeUtc = sent, CreationTimeUtc = sent, LastModificationTimeUtc = sent,
                };
                if (html) msg.BodyHtml = i == 2 ? Samples.HostileHtml : Samples.Html(subject, text);
                msg.Recipients.Add(new RecipientItem { DisplayName = to.Name, EmailAddress = to.Email });
                if (i % 5 == 0) msg.Recipients.Add(new RecipientItem { DisplayName = "Accounts", EmailAddress = "accounts@harrow.example", RecipientType = 2 });
                var files = large ? LargeFiles(rnd, i) : SmallFiles(rnd, i);
                foreach (var (name, data) in files)
                    msg.Attachments.Add(new AttachmentItem { FileName = name, Content = data, MimeType = Samples.Mime(name) });
                session.AddMessage(folder, msg);
                attachments += files.Count;
                perFolder[folder] = perFolder.GetValueOrDefault(folder) + 1;
                if (!large)
                    list.Add(new EmailInfo(folder, subject, from.Email, sent, html,
                        files.Select(f => new AttachmentInfo(f.Name, f.Data.Length, Convert.ToHexStringLower(SHA256.HashData(f.Data)))).ToArray()));
                if (large && (i + 1) % 20_000 == 0) Console.WriteLine($"  {i + 1:N0} emails");
            }
            session.Complete();
        }
        var manifest = new { emails = count, attachments, folders = perFolder, messages = list };
        File.WriteAllText(Path.ChangeExtension(path, ".json"),
            JsonSerializer.Serialize(manifest, new JsonSerializerOptions { WriteIndented = true, Encoder = System.Text.Encodings.Web.JavaScriptEncoder.UnsafeRelaxedJsonEscaping }));
        Console.WriteLine($"{Path.GetFileName(path)}: {count:N0} emails, {attachments:N0} attachments, {new FileInfo(path).Length / 1048576.0:N1} MB");
    }

    static string Text(Random rnd, int words)
    {
        var sb = new StringBuilder("Hello,\r\n\r\n");
        for (var i = 0; i < words; i++) sb.Append(Words[rnd.Next(Words.Length)]).Append(i % 24 == 23 ? ".\r\n" : " ");
        return sb.ToString();
    }

    static List<(string Name, byte[] Data)> SmallFiles(Random rnd, int i)
    {
        var files = new List<(string, byte[])>();
        if (i % 4 == 0) files.Add(($"Renewal terms {i + 1}.pdf", Samples.Pdf($"Renewal terms {i + 1}", rnd, 20_000)));
        if (i % 6 == 0) files.Add(("Signature page.png", Samples.Png(320, 120)));
        if (i % 10 == 0) files.Add(("Cost comparison.xlsx", Samples.Xlsx()));
        if (i % 10 == 5) files.Add(("Meeting notes.docx", Samples.Docx()));
        if (i % 9 == 0) files.Add(("Läs mig.txt", Encoding.UTF8.GetBytes("Plain text attachment, åäö.\r\nSecond line.\r\n")));
        return files;
    }

    static List<(string Name, byte[] Data)> LargeFiles(Random rnd, int i) =>
        i % 3 == 0 ? [($"Report {i + 1}.pdf", Samples.Pdf($"Report {i + 1}", rnd, 84_000))] : [];
}

static class Singles
{
    public static void Write(string dir)
    {
        var pdf = Samples.Pdf("Renewal terms", new Random(1), 4_000);
        using (var email = new MsgKit.Email(new MsgKit.Sender("priya@northgate.example", "Priya Nair"), "Contract renewal: draft terms"))
        {
            email.Recipients.AddTo("tom@harrow.example", "Tom Reyes");
            email.Recipients.AddCc("accounts@harrow.example", "Accounts");
            email.BodyText = "Hi Tom,\r\n\r\nThe draft terms for the contract renewal are attached.\r\n\r\nThanks,\r\nPriya";
            email.BodyHtml = Samples.Html("Contract renewal", email.BodyText);
            email.SentOn = new DateTime(2022, 3, 14, 10, 42, 7, DateTimeKind.Utc);
            email.ReceivedOn = email.SentOn;
            email.Attachments.Add(new MemoryStream(pdf), "Renewal terms.pdf");
            email.Attachments.Add(new MemoryStream(Samples.Xlsx()), "Cost comparison.xlsx");
            email.Save(Path.Combine(dir, "contract-renewal.msg"));
        }
        var eml = "From: Sam Okoro <sam@okoro.example>\r\nTo: Tom Reyes <tom@harrow.example>\r\nSubject: =?utf-8?B?" +
            Convert.ToBase64String(Encoding.UTF8.GetBytes("Site visit notes – Zoë")) + "?=\r\nDate: Tue, 11 Oct 2022 09:15:00 +0200\r\n" +
            "Message-ID: <notes@okoro.example>\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=\"mix\"\r\n\r\n" +
            "--mix\r\nContent-Type: multipart/alternative; boundary=\"alt\"\r\n\r\n--alt\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nNotes from the site visit.\r\n" +
            "--alt\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<p>Notes from the <b>site visit</b>.</p>\r\n--alt--\r\n" +
            "--mix\r\nContent-Type: image/png; name=\"site.png\"\r\nContent-Disposition: attachment; filename=\"site.png\"\r\nContent-Transfer-Encoding: base64\r\n\r\n" +
            Convert.ToBase64String(Samples.Png(200, 100), Base64FormattingOptions.InsertLineBreaks) + "\r\n--mix--\r\n";
        File.WriteAllText(Path.Combine(dir, "site-visit-notes.eml"), eml, new UTF8Encoding(false));
        File.WriteAllText(Path.Combine(dir, "plain.eml"),
            "From: accounts@harrow.example\r\nTo: tom@harrow.example\r\nSubject: Invoice 2291\r\nDate: Wed, 2 Feb 2022 08:00:00 +0000\r\n\r\nCovers the licence renewal for the year.\r\n");
        File.WriteAllText(Path.Combine(dir, "hostile.eml"),
            "From: attacker@bad.example\r\nTo: tom@harrow.example\r\nSubject: Hostile HTML\r\nDate: Wed, 2 Feb 2022 08:00:00 +0000\r\nMIME-Version: 1.0\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" + Samples.HostileHtml);
        Console.WriteLine("contract-renewal.msg, site-visit-notes.eml, plain.eml, hostile.eml");
    }
}

static class Samples
{
    // Every way of running code or calling out that the reader must block.
    public const string HostileHtml = """
        <html><head><meta http-equiv="refresh" content="0;url=http://127.0.0.1:9/refresh"><base href="http://127.0.0.1:9/">
        <link rel="stylesheet" href="http://127.0.0.1:9/style.css"><style>@import url(http://127.0.0.1:9/import.css); body{background:url(http://127.0.0.1:9/bg.png)}</style></head>
        <body onload="document.title='HACKED'"><h1>Hostile email</h1><script>document.title='HACKED';parent.document.title='HACKED'</script>
        <img src="http://127.0.0.1:9/track.png" onerror="document.title='HACKED'"><img src=x onerror=document.title='HACKED'>
        <svg onload="document.title='HACKED'"><circle r="9"/></svg><iframe src="http://127.0.0.1:9/frame"></iframe>
        <object data="http://127.0.0.1:9/object"></object><a href="javascript:document.title='HACKED'">script link</a>
        <form action="http://127.0.0.1:9/form"><input name="password"><button>Send</button></form><p>Visible text stays. Reference hostileword</p></body></html>
        """;

    public static string Html(string title, string text) =>
        $"<html><body style=\"font-family:Calibri,sans-serif\"><h2 style=\"color:#0B5F73\">{Esc(title)}</h2>" +
        string.Concat(text.Split("\r\n\r\n").Select(p => $"<p>{Esc(p).Replace("\r\n", "<br>")}</p>")) + "</body></html>";

    static string Esc(string s) => System.Net.WebUtility.HtmlEncode(s);

    public static string Mime(string name) => Path.GetExtension(name) switch
    {
        ".pdf" => "application/pdf", ".png" => "image/png", ".txt" => "text/plain",
        ".xlsx" => "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
        ".docx" => "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
        _ => "application/octet-stream",
    };

    // A valid one-page PDF, padded to a realistic size with random data that can't be compressed away.
    public static byte[] Pdf(string title, Random rnd, int padding)
    {
        using var ms = new MemoryStream();
        var offsets = new List<long>();
        void W(string s) => ms.Write(Encoding.Latin1.GetBytes(s));
        void Obj(string body) { offsets.Add(ms.Position); W($"{offsets.Count} 0 obj\n{body}\nendobj\n"); }
        W("%PDF-1.4\n");
        Obj("<< /Type /Catalog /Pages 2 0 R >>");
        Obj("<< /Type /Pages /Kids [3 0 R] /Count 1 >>");
        Obj("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>");
        var text = $"BT /F1 24 Tf 60 760 Td ({title}) Tj /F1 12 Tf 0 -36 Td (This is a made-up document for testing OpenPST.) Tj 0 -20 Td (1. The agreement renews for twelve months.) Tj 0 -20 Td (2. Support is available on working days.) Tj ET";
        Obj($"<< /Length {text.Length} >>\nstream\n{text}\nendstream");
        Obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>");
        var pad = new byte[padding]; rnd.NextBytes(pad);
        offsets.Add(ms.Position); W($"6 0 obj\n<< /Length {padding} >>\nstream\n"); ms.Write(pad); W("\nendstream\nendobj\n");
        var xref = ms.Position;
        W($"xref\n0 {offsets.Count + 1}\n0000000000 65535 f \n");
        foreach (var o in offsets) W($"{o:D10} 00000 n \n");
        W($"trailer\n<< /Size {offsets.Count + 1} /Root 1 0 R >>\nstartxref\n{xref}\n%%EOF\n");
        return ms.ToArray();
    }

    public static byte[] Png(int w, int h)
    {
        var raw = new MemoryStream();
        for (var y = 0; y < h; y++)
        {
            raw.WriteByte(0);
            for (var x = 0; x < w; x++)
            {
                var ink = Math.Abs(y - h / 2 - Math.Sin(x / 14.0) * h / 4) < 2.5;
                raw.Write(ink ? [11, 95, 115] : [255, 255, 255]);
            }
        }
        var z = new MemoryStream();
        using (var d = new ZLibStream(z, CompressionLevel.Optimal, true)) d.Write(raw.ToArray());
        var png = new MemoryStream();
        png.Write([137, 80, 78, 71, 13, 10, 26, 10]);
        var hdr = new byte[13];
        System.Buffers.Binary.BinaryPrimitives.WriteInt32BigEndian(hdr, w);
        System.Buffers.Binary.BinaryPrimitives.WriteInt32BigEndian(hdr.AsSpan(4), h);
        hdr[8] = 8; hdr[9] = 2;
        void Chunk(string type, byte[] data)
        {
            var body = Encoding.ASCII.GetBytes(type).Concat(data).ToArray();
            var b = new byte[4];
            System.Buffers.Binary.BinaryPrimitives.WriteInt32BigEndian(b, data.Length); png.Write(b); png.Write(body);
            uint c = 0xFFFFFFFF;
            foreach (var v in body) { c ^= v; for (var k = 0; k < 8; k++) c = (c & 1) != 0 ? (c >> 1) ^ 0xEDB88320 : c >> 1; }
            System.Buffers.Binary.BinaryPrimitives.WriteUInt32BigEndian(b, ~c); png.Write(b);
        }
        Chunk("IHDR", hdr); Chunk("IDAT", z.ToArray()); Chunk("IEND", []);
        return png.ToArray();
    }

    static byte[] Zip(params (string Name, string Text)[] parts)
    {
        var ms = new MemoryStream();
        using (var zip = new ZipArchive(ms, ZipArchiveMode.Create, true))
            foreach (var (name, text) in parts)
            {
                var e = zip.CreateEntry(name); e.LastWriteTime = new DateTimeOffset(2022, 3, 14, 0, 0, 0, TimeSpan.Zero);
                using var s = e.Open(); s.Write(Encoding.UTF8.GetBytes("<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>" + text));
            }
        return ms.ToArray();
    }

    const string Rel = "http://schemas.openxmlformats.org/officeDocument/2006/relationships";
    const string Pkg = "http://schemas.openxmlformats.org/package/2006";

    public static byte[] Xlsx() => Zip(
        ("[Content_Types].xml", $"<Types xmlns=\"{Pkg}/content-types\"><Default Extension=\"rels\" ContentType=\"application/vnd.openxmlformats-package.relationships+xml\"/><Override PartName=\"/xl/workbook.xml\" ContentType=\"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml\"/><Override PartName=\"/xl/worksheets/sheet1.xml\" ContentType=\"application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml\"/></Types>"),
        ("_rels/.rels", $"<Relationships xmlns=\"{Pkg}/relationships\"><Relationship Id=\"rId1\" Type=\"{Rel}/officeDocument\" Target=\"xl/workbook.xml\"/></Relationships>"),
        ("xl/workbook.xml", $"<workbook xmlns=\"http://schemas.openxmlformats.org/spreadsheetml/2006/main\" xmlns:r=\"{Rel}\"><sheets><sheet name=\"Costs\" sheetId=\"1\" r:id=\"rId1\"/></sheets></workbook>"),
        ("xl/_rels/workbook.xml.rels", $"<Relationships xmlns=\"{Pkg}/relationships\"><Relationship Id=\"rId1\" Type=\"{Rel}/worksheet\" Target=\"worksheets/sheet1.xml\"/></Relationships>"),
        ("xl/worksheets/sheet1.xml", "<worksheet xmlns=\"http://schemas.openxmlformats.org/spreadsheetml/2006/main\"><sheetData>" +
            "<row r=\"1\"><c r=\"A1\" t=\"inlineStr\"><is><t>Item</t></is></c><c r=\"B1\" t=\"inlineStr\"><is><t>2021</t></is></c><c r=\"C1\" t=\"inlineStr\"><is><t>2022</t></is></c></row>" +
            "<row r=\"2\"><c r=\"A2\" t=\"inlineStr\"><is><t>Support</t></is></c><c r=\"B2\"><v>1200</v></c><c r=\"C2\"><v>1350</v></c></row>" +
            "<row r=\"3\"><c r=\"A3\" t=\"inlineStr\"><is><t>Licence</t></is></c><c r=\"B3\"><v>800</v></c><c r=\"C3\"><v>820.5</v></c></row></sheetData></worksheet>"));

    public static byte[] Docx() => Zip(
        ("[Content_Types].xml", $"<Types xmlns=\"{Pkg}/content-types\"><Default Extension=\"rels\" ContentType=\"application/vnd.openxmlformats-package.relationships+xml\"/><Override PartName=\"/word/document.xml\" ContentType=\"application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml\"/></Types>"),
        ("_rels/.rels", $"<Relationships xmlns=\"{Pkg}/relationships\"><Relationship Id=\"rId1\" Type=\"{Rel}/officeDocument\" Target=\"word/document.xml\"/></Relationships>"),
        ("word/document.xml", "<w:document xmlns:w=\"http://schemas.openxmlformats.org/wordprocessingml/2006/main\"><w:body>" +
            "<w:p><w:pPr><w:pStyle w:val=\"Heading1\"/></w:pPr><w:r><w:t>Meeting notes</w:t></w:r></w:p>" +
            "<w:p><w:r><w:t xml:space=\"preserve\">We agreed the </w:t></w:r><w:r><w:rPr><w:b/></w:rPr><w:t>delivery date</w:t></w:r><w:r><w:t xml:space=\"preserve\"> for the harbour office.</w:t></w:r></w:p>" +
            "<w:tbl><w:tr><w:tc><w:p><w:r><w:t>Task</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>Owner</w:t></w:r></w:p></w:tc></w:tr>" +
            "<w:tr><w:tc><w:p><w:r><w:t>Send terms</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>Priya</w:t></w:r></w:p></w:tc></w:tr></w:tbl></w:body></w:document>"));
}
