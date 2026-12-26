package index

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestMillion measures an index of 1,000,000 emails. Set OPENPST_MILLION to a folder to keep it in;
// it is made on the first run, which takes a few minutes.
func TestMillion(t *testing.T) {
	dir := os.Getenv("OPENPST_MILLION")
	if dir == "" {
		t.Skip("set OPENPST_MILLION to a folder")
	}
	const total, batch = 1_000_000, 1000
	r := rand.New(rand.NewSource(1))
	words := make([]string, 60_000)
	for i := range words {
		words[i] = fmt.Sprintf("w%s", string([]byte{'a' + byte(r.Intn(26)), 'a' + byte(r.Intn(26)), 'a' + byte(i%26), 'a' + byte(i/26%26), 'a' + byte(i/676%26), 'a' + byte(i/17576%26)}))
	}
	z := rand.NewZipf(r, 1.1, 5, uint64(len(words)-1))
	x, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	sources, _ := x.Sources()
	if len(sources) == 0 {
		start := time.Now()
		for s := range 10 {
			id, err := x.AddSource(Source{Path: fmt.Sprint("file ", s), Name: "x", Status: Indexing})
			if err != nil {
				t.Fatal(err)
			}
			folders, _ := x.Start(id, total/10, []Folder{{Node: 1, Path: "Inbox"}, {Node: 2, Path: "Sent"}})
			for done := 0; done < total/10; done += batch {
				emails := make([]Email, batch)
				for i := range emails {
					var b strings.Builder
					for range 100 {
						b.WriteString(words[z.Uint64()])
						b.WriteByte(' ')
					}
					emails[i] = Email{
						Folder: folders[uint32(1+i%2)], Subject: "Subject " + words[z.Uint64()], Sender: "Person " + words[r.Intn(500)],
						SenderEmail: words[r.Intn(500)] + "@a.example", Sent: 1_500_000_000 + int64(r.Intn(200_000_000)), Body: b.String(), Snippet: b.String()[:150], Files: i%4 == 0,
					}
				}
				if err := x.Add(id, emails, 0, done+batch); err != nil {
					t.Fatal(err)
				}
			}
			if err := x.Finish(id); err != nil {
				t.Fatal(err)
			}
		}
		t.Logf("made in %v", time.Since(start))
		x.Close()
		if x, err = Open(dir); err != nil {
			t.Fatal(err)
		}
	}
	defer x.Close()
	start := time.Now()
	if err := x.Load(); err != nil {
		t.Fatal(err)
	}
	t.Logf("ready in %v", time.Since(start))
	for _, q := range []Query{
		{Text: words[0]}, {Text: words[20]}, {Text: words[30_000]}, {Text: words[0] + " " + words[1] + " " + words[2]},
		{Text: `"` + words[0] + " " + words[1] + `"`}, {Text: "w"}, {Text: "wa"}, {Text: words[20], Files: true, Sender: "person"}, {},
	} {
		start := time.Now()
		ids, err := x.Search(context.Background(), q)
		if err != nil {
			t.Fatal(err)
		}
		page, err := x.Emails(ids[:min(60, len(ids))])
		if err != nil {
			t.Fatal(err)
		}
		took := time.Since(start)
		t.Logf("%-32.32q %8d emails, first %d shown in %v", q.Text, len(ids), len(page), took)
		if took > 2*time.Second {
			t.Errorf("%q took %v", q.Text, took)
		}
	}
	var m runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m)
	info, _ := os.Stat(dir + "/" + FileName)
	t.Logf("memory in use %d MB, index file %d MB", m.HeapAlloc>>20, info.Size()>>20)
}
