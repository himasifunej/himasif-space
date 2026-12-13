package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/store"
)

// The clock of these tests: Monday 7 December 2026, 10.00 WIB.
var notesNow = time.Date(2026, 12, 7, 3, 0, 0, 0, time.UTC)

type prokerOrg struct {
	*org
	kTok, aTok, bTok, hTok string
	aID, hID               id.ID
	sid                    id.ID
}

// newProkerOrg: a Mediatek kadiv, two Mediatek members (A, B) and a Humas
// member (H).
func newProkerOrg(t *testing.T) *prokerOrg {
	o := newOrg(t)
	o.srv.now = func() time.Time { return notesNow }
	po := &prokerOrg{org: o}
	po.kTok, _ = o.kadiv("mediatek", "np-kadiv@himasif.test")
	var acc api.InvitationAcceptResponse
	po.aTok, acc = o.join(po.kTok, o.period.ID, "mediatek", "np-a@himasif.test", "Anggota A")
	po.aID = acc.User.ID
	po.bTok, _ = o.join(po.kTok, o.period.ID, "mediatek", "np-b@himasif.test", "Anggota B")
	po.hTok, acc = o.join(o.admin, o.period.ID, "humas", "np-h@himasif.test", "Humas H")
	po.hID = acc.User.ID
	po.sid = o.spaceID(po.aTok, "division-mediatek")
	return po
}

func (po *prokerOrg) proker(name string, chair *id.ID) api.Proker {
	po.t.Helper()
	var pk api.Proker
	if c := po.call("POST", "/api/periods/"+po.period.ID.String()+"/prokers", po.kTok, api.ProkerRequest{Name: name, DivisionID: po.div["mediatek"].ID, ChairID: chair}, &pk); c != 201 {
		po.t.Fatalf("create proker = %d", c)
	}
	return pk
}

// Decision 2: only the organising division's kadiv makes a proker; its
// main note is made with it and is read by every board member.
func TestProkerOnlyKadivAndMainNote(t *testing.T) {
	po := newProkerOrg(t)
	path := "/api/periods/" + po.period.ID.String() + "/prokers"
	if c, code := po.errCode("POST", path, po.aTok, api.ProkerRequest{Name: "ITC", DivisionID: po.div["mediatek"].ID}); c != 403 || code != api.CodeForbidden {
		t.Fatalf("member makes proker = %d %s", c, code)
	}
	if c, _ := po.errCode("POST", path, po.admin, api.ProkerRequest{Name: "ITC", DivisionID: po.div["mediatek"].ID}); c != 403 {
		t.Fatalf("admin makes proker = %d", c)
	}
	pk := po.proker("ITC", &po.aID)
	if pk.NoteID == nil || pk.Chair == nil || pk.Chair.ID != po.aID || !pk.CanManage {
		t.Fatalf("proker %+v", pk)
	}
	if c, _ := po.errCode("POST", path, po.kTok, api.ProkerRequest{Name: "itc", DivisionID: po.div["mediatek"].ID}); c != 409 {
		t.Fatalf("same name = %d", c)
	}
	var main api.Note
	if c := po.call("GET", "/api/notes/"+pk.NoteID.String(), po.hTok, nil, &main); c != 200 {
		t.Fatalf("humas reads main note = %d", c)
	}
	if main.Kind != api.NoteKindProker || main.Visibility != api.NoteVisibilityPengurus || main.Proker == nil || main.Proker.Name != "ITC" || main.Permissions.Manage {
		t.Fatalf("main note as humas %+v", main)
	}
	var list api.List[api.Proker]
	po.call("GET", path, po.hTok, nil, &list)
	if len(list.Items) != 1 || list.Items[0].CanManage {
		t.Fatalf("prokers as humas %+v", list.Items)
	}
	// The kind filter finds it, across Spaces.
	var notes api.List[api.Note]
	po.call("GET", "/api/periods/"+po.period.ID.String()+"/notes?kind=proker", po.hTok, nil, &notes)
	if len(notes.Items) != 1 || notes.Items[0].ID != *pk.NoteID {
		t.Fatalf("proker notes %+v", notes.Items)
	}
	po.call("GET", "/api/periods/"+po.period.ID.String()+"/notes?proker="+pk.ID.String(), po.hTok, nil, &notes)
	if len(notes.Items) != 1 {
		t.Fatalf("notes of proker %+v", notes.Items)
	}
}

// Decision 1: a private note is read by its writer only.
func TestNotePrivateNotReadByOthers(t *testing.T) {
	po := newProkerOrg(t)
	var n api.Note
	if c := po.call("POST", "/api/spaces/"+po.sid.String()+"/notes", po.aTok, api.NoteCreateRequest{Title: "Rahasia", Kind: api.NoteKindPribadi, Content: []api.NoteBlock{para("isi")}}, &n); c != 201 {
		t.Fatalf("create = %d", c)
	}
	if n.Visibility != api.NoteVisibilityPrivate || n.Kind != api.NoteKindPribadi {
		t.Fatalf("private note %+v", n)
	}
	for name, tok := range map[string]string{"B": po.bTok, "kadiv": po.kTok, "humas": po.hTok, "admin": po.admin} {
		if c, _ := po.errCode("GET", "/api/notes/"+n.ID.String(), tok, nil); c != 404 {
			t.Fatalf("%s reads private note = %d", name, c)
		}
		var list api.List[api.Note]
		po.call("GET", "/api/periods/"+po.period.ID.String()+"/notes", tok, nil, &list)
		for _, x := range list.Items {
			if x.ID == n.ID {
				t.Fatalf("%s lists private note", name)
			}
		}
	}
	var sl api.List[api.Note]
	po.call("GET", "/api/spaces/"+po.sid.String()+"/notes", po.bTok, nil, &sl)
	if len(sl.Items) != 0 {
		t.Fatalf("space list as B %+v", sl.Items)
	}
	if c := po.call("GET", "/api/notes/"+n.ID.String(), po.aTok, nil, nil); c != 200 {
		t.Fatalf("writer reads = %d", c)
	}
	// Only its writer opens it up.
	vis := api.NoteVisibilityDivision
	if c, _ := po.errCode("PUT", "/api/notes/"+n.ID.String()+"/meta", po.bTok, api.NoteMetaRequest{Visibility: &vis}); c != 403 && c != 404 {
		t.Fatalf("B opens private note = %d", c)
	}
	if c := po.call("PUT", "/api/notes/"+n.ID.String()+"/meta", po.aTok, api.NoteMetaRequest{Visibility: &vis}, nil); c != 200 {
		t.Fatalf("writer opens = %d", c)
	}
	if c := po.call("GET", "/api/notes/"+n.ID.String(), po.bTok, nil, nil); c != 200 {
		t.Fatalf("B reads after opening = %d", c)
	}
	if c, _ := po.errCode("GET", "/api/notes/"+n.ID.String(), po.hTok, nil); c != 404 {
		t.Fatalf("humas reads a division note = %d", c)
	}
}

// Decision 2: a proker meeting gets its own note; its notulen, of another
// division, writes it; the trash keeps a deleted note.
func TestProkerMeetingNoteAndNotulen(t *testing.T) {
	po := newProkerOrg(t)
	pk := po.proker("ITC", nil)
	start := notesNow.Add(2 * time.Hour)
	end := start.Add(time.Hour)
	var m api.Meeting
	if c := po.call("POST", "/api/spaces/"+po.sid.String()+"/meetings", po.kTok,
		api.MeetingRequest{Title: "Eval TM 1", StartsAt: start, EndsAt: &end, TimeZone: "Asia/Jakarta", ProkerID: &pk.ID, NotetakerID: &po.hID}, &m); c != 201 {
		t.Fatalf("create meeting = %d", c)
	}
	if m.NoteID == nil || m.Proker == nil || m.Proker.ID != pk.ID || m.Notetaker == nil || m.Notetaker.ID != po.hID {
		t.Fatalf("meeting %+v", m)
	}
	var n api.Note
	if c := po.call("GET", "/api/notes/"+m.NoteID.String(), po.hTok, nil, &n); c != 200 {
		t.Fatalf("notulen reads = %d", c)
	}
	if n.Kind != api.NoteKindRapat || n.Proker == nil || !n.Permissions.Manage || n.TemplateKind != api.TemplateEvaluation {
		t.Fatalf("meeting note as notulen %+v", n)
	}
	if c := po.call("POST", "/api/notes/"+n.ID.String()+"/lock", po.hTok, nil, nil); c != 200 {
		t.Fatalf("notulen lock = %d", c)
	}
	if c := po.call("PUT", "/api/notes/"+n.ID.String(), po.hTok, api.NoteWriteRequest{Title: n.Title, Content: []api.NoteBlock{para("hasil eval")}, ExpectedVersion: n.Version}, nil); c != 200 {
		t.Fatalf("notulen saves = %d", c)
	}
	// An older client sends neither field: the proker stays.
	upd := api.MeetingRequest{Title: "Eval TM 1", StartsAt: start, EndsAt: &end, TimeZone: "Asia/Jakarta", NoteID: m.NoteID, ExpectedVersion: m.Version}
	if c := po.call("PUT", "/api/meetings/"+m.ID.String(), po.kTok, upd, &m); c != 200 || m.Proker == nil || m.Notetaker == nil {
		t.Fatalf("old client update = %d %+v", c, m)
	}
	// Trash and restore.
	if c := po.call("POST", "/api/notes/"+n.ID.String()+"/lock", po.kTok, api.NoteLockRequest{}, nil); c == 200 {
		t.Fatal("kadiv locks a note the notulen holds")
	}
	po.call("DELETE", "/api/notes/"+n.ID.String()+"/lock", po.hTok, nil, nil)
	if c := po.call("DELETE", "/api/notes/"+n.ID.String(), po.kTok, nil, nil); c != 204 {
		t.Fatalf("delete = %d", c)
	}
	var trash struct{ Items []trashedNote }
	po.call("GET", "/api/periods/"+po.period.ID.String()+"/notes/trash", po.kTok, nil, &trash)
	if len(trash.Items) != 1 || trash.Items[0].ID != n.ID {
		t.Fatalf("trash %+v", trash.Items)
	}
	h2, _ := po.join(po.admin, po.period.ID, "humas", "np-h2@himasif.test", "Humas Lain")
	if c, _ := po.errCode("POST", "/api/notes/"+n.ID.String()+"/restore", h2, nil); c != 404 {
		t.Fatalf("another humas member restores = %d", c)
	}
	if c := po.call("POST", "/api/notes/"+n.ID.String()+"/restore", po.kTok, nil, nil); c != 200 {
		t.Fatalf("restore = %d", c)
	}
}

// Decision 3: H+1 the notulen, H+2 the ketua proker, H+3 the kadiv, while
// the meeting's note is empty; nothing once it is filled.
func TestNotulenChainWithFakeClock(t *testing.T) {
	po := newProkerOrg(t)
	var bID id.ID
	po.st.DB().QueryRow(context.Background(), `select id from users where email='np-b@himasif.test'`).Scan(&bID)
	var kID id.ID
	po.st.DB().QueryRow(context.Background(), `select id from users where email='np-kadiv@himasif.test'`).Scan(&kID)
	pk := po.proker("ITC", &bID)
	start := notesNow.Add(time.Hour) // Mon 7 Dec 11.00 WIB
	end := start.Add(time.Hour)
	var m api.Meeting
	if c := po.call("POST", "/api/spaces/"+po.sid.String()+"/meetings", po.kTok,
		api.MeetingRequest{Title: "Rapat inti 1", StartsAt: start, EndsAt: &end, TimeZone: "Asia/Jakarta", ProkerID: &pk.ID, NotetakerID: &po.hID}, &m); c != 201 {
		t.Fatalf("create meeting = %d", c)
	}
	ctx := context.Background()
	run := func(at time.Time) {
		t.Helper()
		po.srv.now = func() time.Time { return at }
		if err := po.st.Tx(ctx, func(q store.Querier) error { return po.srv.scheduleNotulen(ctx, q) }); err != nil {
			t.Fatal(err)
		}
	}
	who := func(step int) []id.ID {
		t.Helper()
		rows, err := po.st.DB().Query(ctx, `select distinct d.recipient_id from delivery_events e join delivery_recipients d on d.event_id=e.id where e.event_key like $1 order by 1`,
			"%notulen:"+m.ID.String()+":"+string(rune('0'+step)))
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []id.ID
		for rows.Next() {
			var u id.ID
			rows.Scan(&u)
			out = append(out, u)
		}
		return out
	}
	wib := time.FixedZone("WIB", 7*3600)
	run(time.Date(2026, 12, 7, 20, 0, 0, 0, wib)) // the same day: nothing
	run(time.Date(2026, 12, 8, 8, 59, 0, 0, wib))
	if len(who(1)) != 0 {
		t.Fatal("H+1 before 09.00")
	}
	run(time.Date(2026, 12, 8, 9, 0, 0, 0, wib))
	run(time.Date(2026, 12, 8, 9, 30, 0, 0, wib)) // twice: one event
	if got := who(1); len(got) != 1 || got[0] != po.hID {
		t.Fatalf("H+1 = %v, want notulen", got)
	}
	run(time.Date(2026, 12, 9, 9, 0, 0, 0, wib))
	if got := who(2); len(got) != 1 || got[0] != bID {
		t.Fatalf("H+2 = %v, want ketua", got)
	}
	run(time.Date(2026, 12, 10, 9, 0, 0, 0, wib))
	if got := who(3); len(got) != 1 || got[0] != kID {
		t.Fatalf("H+3 = %v, want kadiv", got)
	}
	var key string
	po.st.DB().QueryRow(ctx, `select message_key from delivery_events where event_key like $1`, "%notulen:"+m.ID.String()+":1").Scan(&key)
	if key != "notulen" {
		t.Fatalf("message key %q", key)
	}

	// A second meeting whose note is filled on the day: no chain.
	var m2 api.Meeting
	po.srv.now = func() time.Time { return notesNow }
	po.call("POST", "/api/spaces/"+po.sid.String()+"/meetings", po.kTok,
		api.MeetingRequest{Title: "Rapat inti 2", StartsAt: start, EndsAt: &end, TimeZone: "Asia/Jakarta", ProkerID: &pk.ID, NotetakerID: &po.hID}, &m2)
	var n api.Note
	po.call("POST", "/api/notes/"+m2.NoteID.String()+"/lock", po.hTok, nil, nil)
	po.call("GET", "/api/notes/"+m2.NoteID.String(), po.hTok, nil, &n)
	if c := po.call("PUT", "/api/notes/"+n.ID.String(), po.hTok, api.NoteWriteRequest{Title: n.Title, Content: []api.NoteBlock{para("notulen")}, ExpectedVersion: n.Version}, nil); c != 200 {
		t.Fatalf("fill = %d", c)
	}
	run(time.Date(2026, 12, 8, 9, 0, 0, 0, wib))
	var count int
	po.st.DB().QueryRow(ctx, `select count(*) from delivery_events where event_key like $1`, "%notulen:"+m2.ID.String()+"%").Scan(&count)
	if count != 0 {
		t.Fatalf("filled meeting chain events = %d", count)
	}
	// The notulen, of Humas, sees the reminder in Space (outbound is off
	// in tests, so the visibility rule is asked directly).
	po.srv.now = func() time.Time { return time.Date(2026, 12, 8, 9, 5, 0, 0, wib) }
	u, err := po.st.UserByID(ctx, po.hID)
	if err != nil {
		t.Fatal(err)
	}
	var d api.Delivery
	if err := po.st.DB().QueryRow(ctx, `select e.source_kind, e.source_id, e.space_id, e.related_kind, e.related_id from delivery_events e where e.event_key like $1`,
		"%notulen:"+m.ID.String()+":1").Scan(&d.SourceKind, &d.SourceID, &d.SpaceID, &d.RelatedKind, &d.RelatedID); err != nil {
		t.Fatal(err)
	}
	if !po.srv.deliveryVisible(ctx, po.st.DB(), &principal{User: u}, d) {
		t.Fatal("notulen does not see the chain reminder")
	}
}

// Decision 4: the AI adds blocks marked with its name, never overwrites
// people's blocks, has a history and an undo, deletes to the trash, and
// follows the member's rights.
func TestAINotesTools(t *testing.T) {
	po := newProkerOrg(t)
	pk := po.proker("ITC 2026", nil)
	start := notesNow.Add(2 * time.Hour)
	end := start.Add(time.Hour)
	var m api.Meeting
	po.call("POST", "/api/spaces/"+po.sid.String()+"/meetings", po.kTok,
		api.MeetingRequest{Title: "Eval TM 1", StartsAt: start, EndsAt: &end, TimeZone: "Asia/Jakarta", ProkerID: &pk.ID, NotetakerID: &po.aID}, &m)

	tok := po.aiToken(po.aTok, "Muse", api.ScopeNotesRead, api.ScopeNotesWrite).Token
	readOnly := po.aiToken(po.aTok, "Baca", api.ScopeNotesRead).Token

	// tools/list carries the note tools by scope.
	_, res, _ := po.mcpCall(readOnly, nil, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
	b, _ := json.Marshal(res.Result)
	if !strings.Contains(string(b), "cari_catatan") || strings.Contains(string(b), "tambah_ke_catatan") {
		t.Fatalf("read-only tools/list %s", b)
	}
	if tr := po.tool(readOnly, "tambah_ke_catatan", map[string]any{"proker": "ITC", "isi": "x"}, nil); !tr.IsError || !strings.Contains(tr.Content[0].Text, "notes:write") {
		t.Fatalf("write without scope %+v", tr)
	}

	// "catatan proker ITC, bagian Eval TM 1": the meeting's own note.
	var added struct {
		Catatan  aiNoteOut `json:"catatan"`
		BlokBaru []string  `json:"blokBaru"`
	}
	if tr := po.tool(tok, "tambah_ke_catatan", map[string]any{"proker": "itc", "bagian": "eval tm 1", "isi": "## Hasil\n- konsumsi telat\n- [ ] evaluasi vendor", "kunci": "k1"}, &added); tr.IsError {
		t.Fatalf("append %+v", tr)
	}
	if added.Catatan.ID != "N-"+m.NoteID.String() || len(added.BlokBaru) != 3 {
		t.Fatalf("append result %+v", added)
	}
	// The same kunci again writes nothing twice.
	po.tool(tok, "tambah_ke_catatan", map[string]any{"proker": "itc", "bagian": "eval tm 1", "isi": "## Hasil\n- konsumsi telat\n- [ ] evaluasi vendor", "kunci": "k1"}, nil)
	var n api.Note
	po.call("GET", "/api/notes/"+m.NoteID.String(), po.aTok, nil, &n)
	ai := 0
	for _, bl := range n.Content {
		if bl.Source != nil {
			ai++
			if bl.Source.Kind != api.BlockSourceAI || bl.Source.Name != "Muse" || bl.ID == "" {
				t.Fatalf("AI block %+v", bl)
			}
		}
	}
	if ai != 3 {
		t.Fatalf("AI blocks = %d, want 3", ai)
	}

	// A section of the main note that is no meeting: made as a heading.
	if tr := po.tool(tok, "tambah_ke_catatan", map[string]any{"proker": "ITC", "bagian": "Keputusan penting", "isi": "Vendor diganti."}, nil); tr.IsError {
		t.Fatalf("append to main %+v", tr)
	}
	var main api.Note
	po.call("GET", "/api/notes/"+pk.NoteID.String(), po.kTok, nil, &main)
	for i, bl := range main.Content {
		if bl.Type == api.BlockHeading && bl.Text == "Keputusan penting" {
			next := main.Content[i+1]
			if next.Source == nil || next.Spans[0].Text != "Vendor diganti." {
				t.Fatalf("block after Keputusan penting %+v", next)
			}
		}
	}

	// A person's block is never changed by the AI; its own is.
	var full struct {
		Catatan aiNoteOut `json:"catatan"`
	}
	po.tool(tok, "cari_catatan", map[string]any{"id": "N-" + m.NoteID.String()}, &full)
	var human, mine string
	for _, bl := range n.Content {
		if bl.Source == nil && human == "" {
			human = "x"
		}
	}
	mine = added.BlokBaru[1]
	_ = human
	// Give a human block an ID by writing it through the editor.
	po.call("POST", "/api/notes/"+n.ID.String()+"/lock", po.aTok, nil, nil)
	content := append([]api.NoteBlock{{Type: api.BlockParagraph, ID: "b-orang", Spans: []api.Span{{Text: "tulisan orang"}}}}, n.Content...)
	var saved api.Note
	if c := po.call("PUT", "/api/notes/"+n.ID.String(), po.aTok, api.NoteWriteRequest{Title: n.Title, Content: content, ExpectedVersion: n.Version}, &saved); c != 200 {
		t.Fatalf("save = %d", c)
	}
	// An older client writes the blocks back without id and source: kept.
	stripped := []api.NoteBlock{}
	for _, bl := range saved.Content {
		bl.ID, bl.Source = "", nil
		stripped = append(stripped, bl)
	}
	if c := po.call("PUT", "/api/notes/"+n.ID.String(), po.aTok, api.NoteWriteRequest{Title: n.Title, Content: stripped, ExpectedVersion: saved.Version}, &saved); c != 200 {
		t.Fatalf("old client save = %d", c)
	}
	kept := 0
	for _, bl := range saved.Content {
		if bl.Source != nil {
			kept++
		}
	}
	if kept != 3 {
		t.Fatalf("AI marks after old client save = %d", kept)
	}
	// While A holds the lock, the AI waits.
	if tr := po.tool(tok, "ubah_blok_catatan", map[string]any{"catatan": "N-" + n.ID.String(), "blok": mine, "isi": "- konsumsi telat 30 menit"}, nil); !tr.IsError || !strings.Contains(tr.Content[0].Text, "sedang disunting") {
		// The lock is held by A's app session, not the AI.
		t.Fatalf("edit while locked %+v", tr)
	}
	po.call("DELETE", "/api/notes/"+n.ID.String()+"/lock", po.aTok, nil, nil)
	if tr := po.tool(tok, "ubah_blok_catatan", map[string]any{"catatan": "N-" + n.ID.String(), "blok": "b-orang", "isi": "ganti"}, nil); !tr.IsError || !strings.Contains(tr.Content[0].Text, "ditulis orang") {
		t.Fatalf("AI changes a person's block %+v", tr)
	}
	if tr := po.tool(tok, "ubah_blok_catatan", map[string]any{"catatan": "N-" + n.ID.String(), "blok": mine, "isi": "- konsumsi telat 30 menit"}, nil); tr.IsError {
		t.Fatalf("AI changes its block %+v", tr)
	}
	// Undo the change from the history.
	var hist api.List[api.NoteEvent]
	po.call("GET", "/api/notes/"+n.ID.String()+"/history", po.aTok, nil, &hist)
	var editEvent id.ID
	for _, e := range hist.Items {
		if e.Action == "note.ai.edit" {
			editEvent = e.ID
			break
		}
	}
	if editEvent == id.Nil {
		t.Fatalf("no note.ai.edit in history %+v", hist.Items)
	}
	var undone api.NoteUndoResult
	if c := po.call("POST", "/api/notes/"+n.ID.String()+"/events/"+editEvent.String()+"/undo", po.aTok, nil, &undone); c != 200 {
		t.Fatalf("undo = %d", c)
	}
	for _, bl := range undone.Note.Content {
		if bl.ID == mine && bl.Items[0].Spans[0].Text != "konsumsi telat" {
			t.Fatalf("undo did not restore %+v", bl)
		}
	}
	if c, _ := po.errCode("POST", "/api/notes/"+n.ID.String()+"/events/"+editEvent.String()+"/undo", po.aTok, nil); c != 409 {
		t.Fatalf("second undo = %d", c)
	}
	var audit int
	po.st.DB().QueryRow(context.Background(), `select count(*) from audit_events where action='note.ai.edit' and source='ai'`).Scan(&audit)
	if audit != 1 {
		t.Fatalf("AI audit = %d", audit)
	}

	// buat_catatan pribadi, cari_catatan, hapus_catatan to the trash.
	var made struct {
		Catatan aiNoteOut `json:"catatan"`
	}
	if tr := po.tool(tok, "buat_catatan", map[string]any{"judul": "List hari-H ITC", "isi": "- [ ] banner", "jenis": "list_hari_h", "proker": "ITC"}, &made); tr.IsError {
		t.Fatalf("buat_catatan %+v", tr)
	}
	if made.Catatan.Proker != "ITC 2026" || made.Catatan.Visibilitas != "semua_pengurus" {
		t.Fatalf("made %+v", made.Catatan)
	}
	if tr := po.tool(tok, "buat_catatan", map[string]any{"judul": "Ideku", "jenis": "pribadi"}, &made); tr.IsError || made.Catatan.Visibilitas != "pribadi" {
		t.Fatalf("pribadi %+v %+v", tr, made)
	}
	bTokAI := po.aiToken(po.bTok, "MuseB", api.ScopeNotesRead).Token
	var found struct {
		Catatan []aiNoteOut `json:"catatan"`
	}
	po.tool(bTokAI, "cari_catatan", map[string]any{"kata": "Ideku"}, &found)
	if len(found.Catatan) != 0 {
		t.Fatalf("B's AI finds A's private note %+v", found)
	}
	po.tool(tok, "cari_catatan", map[string]any{"jenis": "list_hari_h"}, &found)
	if len(found.Catatan) != 1 {
		t.Fatalf("by kind %+v", found)
	}
	if tr := po.tool(tok, "hapus_catatan", map[string]any{"catatan": "Ideku"}, nil); tr.IsError {
		t.Fatalf("hapus %+v", tr)
	}
	var trash struct{ Items []trashedNote }
	po.call("GET", "/api/periods/"+po.period.ID.String()+"/notes/trash", po.aTok, nil, &trash)
	if len(trash.Items) != 1 || trash.Items[0].Title != "Ideku" {
		t.Fatalf("trash %+v", trash.Items)
	}

	// buat_proker: members are refused, kadiv may.
	if tr := po.tool(tok, "buat_proker", map[string]any{"nama": "Makrab"}, nil); !tr.IsError || !strings.Contains(tr.Content[0].Text, "kadiv") {
		t.Fatalf("member buat_proker %+v", tr)
	}
	kAI := po.aiToken(po.kTok, "MuseK", api.ScopeNotesRead, api.ScopeNotesWrite).Token
	var mk struct {
		Proker aiProkerOut `json:"proker"`
	}
	if tr := po.tool(kAI, "buat_proker", map[string]any{"nama": "Makrab", "ketua": "Anggota A"}, &mk); tr.IsError || mk.Proker.Ketua != "Anggota A" {
		t.Fatalf("kadiv buat_proker %+v %+v", tr, mk)
	}
	var lp struct {
		Proker []aiProkerOut `json:"proker"`
	}
	// The reply names who reads the main note, as chosen (spacedev E2E).
	if tr := po.tool(kAI, "buat_proker", map[string]any{"nama": "ITC Expo", "visibilitas": "divisi"}, nil); tr.IsError ||
		!strings.Contains(tr.Content[0].Text, "Hanya divisi ini") || strings.Contains(tr.Content[0].Text, "semua pengurus") {
		t.Fatalf("buat_proker divisi reply %+v", tr)
	}
	po.tool(readOnly, "daftar_proker", nil, &lp)
	if len(lp.Proker) != 3 {
		t.Fatalf("daftar_proker %+v", lp)
	}
	// An ambiguous proker name is refused with the choices.
	if tr := po.tool(tok, "tambah_ke_catatan", map[string]any{"proker": "itc", "isi": "x"}, nil); !tr.IsError || !strings.Contains(tr.Content[0].Text, "beberapa") {
		t.Fatalf("ambiguous %+v", tr)
	}
}
