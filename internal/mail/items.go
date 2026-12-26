package mail

import (
	"encoding/binary"
	"fmt"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/vanam-san/openpst/internal/pst"
)

// Field is one line of a contact, appointment or task.
type Field struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// kinds are the Outlook items that are not emails. Those without a kind hold settings and are
// never shown.
var kinds = []struct{ class, kind string }{
	{"IPM.Contact", "contact"}, {"IPM.DistList", "contact"}, {"IPM.Appointment", "event"}, {"IPM.Task", "task"},
	{"IPM.StickyNote", "note"}, {"IPM.Activity", "note"},
	{"IPM.Microsoft.", ""}, {"IPM.Configuration.", ""}, {"IPM.Schedule.FreeBusy", ""}, {"IPM.Rule", ""}, {"IPM.ExtendedRule", ""},
}

// Kind tells what an Outlook item class is: "email" (which includes meeting messages), "contact",
// "event", "task", "note", or "" for settings that are not meant to be seen.
func Kind(class string) string {
	for _, c := range kinds {
		if len(class) >= len(c.class) && strings.EqualFold(class[:len(c.class)], c.class) {
			return c.kind
		}
	}
	return "email"
}

// DetailText returns the details as lines of text.
func (m *Message) DetailText() string {
	var b strings.Builder
	for _, f := range m.Details {
		b.WriteString(f.Name + ": " + f.Value + "\r\n")
	}
	return b.String()
}

// details collects what makes an item a contact, appointment or task. It may also set the item's
// date, because these have none of their own.
func details(out *Message, m *pst.Message) []Field {
	var list []Field
	add := func(name, value string) {
		if value = strings.TrimSpace(value); value != "" {
			list = append(list, Field{name, value})
		}
	}
	str := func(name string, tags ...uint16) {
		for _, t := range tags {
			if s := m.Str(t); t != 0 && strings.TrimSpace(s) != "" {
				add(name, s)
				return
			}
		}
	}
	named := func(name string, set pst.Set, id uint32) { str(name, m.Tag(set, id)) }
	number := func(set pst.Set, id uint32) (int64, bool) {
		t := m.Tag(set, id)
		if t == 0 {
			return 0, false
		}
		return m.Num(t)
	}
	when := func(set pst.Set, id uint32) time.Time {
		if t := m.Tag(set, id); t != 0 {
			return m.Time(t)
		}
		return time.Time{}
	}
	day := func(name string, t time.Time) {
		if !t.IsZero() {
			add(name, t.Format("2 January 2006"))
		}
	}
	class := strings.ToLower(m.Class)
	switch {
	case strings.HasPrefix(class, "ipm.contact"):
		str("Name", 0x3001)
		str("Nickname", 0x3A4F)
		str("Company", 0x3A16)
		str("Job title", 0x3A17)
		str("Department", 0x3A18)
		str("Office", 0x3A19)
		str("Manager", 0x3A4E)
		str("Assistant", 0x3A30)
		for i, base := range []uint32{0x8080, 0x8090, 0x80A0} {
			name := []string{"Email", "Second email", "Third email"}[i]
			address, shown := m.Str(m.Tag(pst.SetAddress, base+3)), m.Str(m.Tag(pst.SetAddress, base+4))
			if !strings.Contains(address, "@") && strings.Contains(shown, "@") {
				address = shown
			}
			add(name, address)
			if i == 0 && out.From.Email == "" {
				out.From = Address{m.Str(0x3001), address}
			}
		}
		str("Business phone", 0x3A08)
		str("Second business phone", 0x3A1B)
		str("Mobile phone", 0x3A1C)
		str("Home phone", 0x3A09)
		str("Second home phone", 0x3A2F)
		str("Other phone", 0x3A1F)
		str("Primary phone", 0x3A1A)
		str("Business fax", 0x3A24)
		str("Home fax", 0x3A25)
		named("Business address", pst.SetAddress, 0x801B)
		named("Home address", pst.SetAddress, 0x801A)
		named("Other address", pst.SetAddress, 0x801C)
		str("Web page", m.Tag(pst.SetAddress, 0x802B), 0x3A51)
		named("Instant messaging", pst.SetAddress, 0x8062)
		day("Birthday", m.Time(0x3A42))
		day("Wedding anniversary", m.Time(0x3A41))
		str("Partner", 0x3A48)
		if out.Subject == "" {
			out.Subject = first(m.Str(0x3001), m.Str(0x3A16))
		}
	case strings.HasPrefix(class, "ipm.distlist"):
		str("Name", 0x3001)
		for _, b := range m.Blobs(m.Tag(pst.SetAddress, 0x8054)) {
			if name, email := oneOff(b); name != "" || email != "" {
				add("Member", Address{name, email}.String())
			}
		}
		if out.Subject == "" {
			out.Subject = m.Str(0x3001)
		}
	case strings.HasPrefix(class, "ipm.appointment"), strings.HasPrefix(class, "ipm.schedule.meeting"):
		start, end := when(pst.SetAppointment, 0x820D), when(pst.SetAppointment, 0x820E)
		if start.IsZero() {
			start, end = m.Time(0x0060), m.Time(0x0061)
		}
		layout := "Monday 2 January 2006, 15:04"
		if all, _ := number(pst.SetAppointment, 0x8215); all != 0 {
			add("When", "All day")
			layout = "Monday 2 January 2006"
		}
		if !start.IsZero() {
			add("Start", start.Local().Format(layout))
			if out.Kind == "event" {
				out.Date = start
			}
		}
		if !end.IsZero() {
			add("End", end.Local().Format(layout))
		}
		named("Location", pst.SetAppointment, 0x8208)
		if again, _ := number(pst.SetAppointment, 0x8223); again != 0 {
			add("Repeats", first(m.Str(m.Tag(pst.SetAppointment, 0x8232)), "Yes"))
		}
		if busy, ok := number(pst.SetAppointment, 0x8205); ok && busy >= 0 && busy < 5 {
			add("Shown as", []string{"Free", "Tentative", "Busy", "Out of office", "Working elsewhere"}[busy])
		}
		named("Attendees", pst.SetAppointment, 0x8238)
	case strings.HasPrefix(class, "ipm.task"):
		if s, ok := number(pst.SetTask, 0x8101); ok && s >= 0 && s < 5 {
			add("Status", []string{"Not started", "In progress", "Complete", "Waiting for someone else", "Deferred"}[s])
		}
		if n, ok := number(pst.SetTask, 0x8102); ok {
			add("Complete", fmt.Sprintf("%d%%", n))
		}
		start, due, done := when(pst.SetTask, 0x8104), when(pst.SetTask, 0x8105), when(pst.SetTask, 0x810F)
		day("Start", start)
		day("Due", due)
		day("Completed", done)
		named("Owner", pst.SetTask, 0x811F)
		for _, t := range []time.Time{due, start} {
			if out.Date.IsZero() {
				out.Date = t
			}
		}
	case strings.HasPrefix(class, "ipm.activity"):
		named("Type", pst.SetLog, 0x8700)
		if t := when(pst.SetLog, 0x8706); !t.IsZero() {
			add("Start", t.Local().Format("Monday 2 January 2006, 15:04"))
			out.Date = t
		}
		if n, ok := number(pst.SetLog, 0x8707); ok {
			add("Length", fmt.Sprintf("%d minutes", n))
		}
	}
	if t := m.TextTag(pst.SetStrings, "Keywords"); t != 0 {
		add("Categories", strings.Join(m.Texts(t), ", "))
	}
	if out.Date.IsZero() && out.Kind != "email" {
		if out.Date = m.Time(0x3007); out.Date.IsZero() { // when it was made
			out.Date = m.Time(0x3008)
		}
	}
	return list
}

// oneOff reads the name and address of a person who is not in an address book, from [MS-OXCDATA] 2.2.5.1.
func oneOff(b []byte) (name, email string) {
	if len(b) < 24 {
		return "", ""
	}
	wide := binary.LittleEndian.Uint16(b[22:])&0x8000 != 0
	rest := b[24:]
	next := func() string {
		if !wide {
			for i, c := range rest {
				if c == 0 {
					s := pst.Decode(rest[:i], 0)
					rest = rest[i+1:]
					return s
				}
			}
			return ""
		}
		var u []uint16
		for len(rest) >= 2 {
			c := binary.LittleEndian.Uint16(rest)
			if rest = rest[2:]; c == 0 {
				return string(utf16.Decode(u))
			}
			u = append(u, c)
		}
		return ""
	}
	name = next()
	next() // the kind of address
	return name, next()
}
