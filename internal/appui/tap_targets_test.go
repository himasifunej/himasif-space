package appui

import (
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/timeutil"
)

// tapTarget is a pressable element of the last frame, from the
// accessibility tree the headless window keeps for screen readers.
type tapTarget struct {
	label string
	x, y  float64
	w, h  float64
}

// Field names and bits of MyGo's internal platform.AccessTree, which the
// Tester keeps but does not export; tapTargets reads them by reflection
// and fails loudly when MyGo renames them.
const (
	accessRoleScroll   = 12 // platform.RoleScroll
	accessStateOff     = 1 << 10
	accessStateDisable = 1 << 1
	accessActionPress  = 1
)

// describeForScreenReaders turns on the access tree, as a screen reader
// asking for it does; the next frame builds it.
func describeForScreenReaders(t *testing.T, tt *ui.Tester) {
	t.Helper()
	rt := reflect.ValueOf(tt).Elem().FieldByName("rt")
	if !rt.IsValid() || rt.IsNil() {
		t.Fatal("ui.Tester has no engine field rt: update describeForScreenReaders for this MyGo")
	}
	on := rt.Elem().FieldByName("access")
	if !on.IsValid() || on.Kind() != reflect.Bool {
		t.Fatal("engine has no access flag: update describeForScreenReaders for this MyGo")
	}
	reflect.NewAt(on.Type(), unsafe.Pointer(on.UnsafeAddr())).Elem().SetBool(true)
	tt.Frame()
}

func tapTargets(t *testing.T, tt *ui.Tester) []tapTarget {
	t.Helper()
	h := reflect.ValueOf(tt).Elem().FieldByName("h")
	if !h.IsValid() || h.IsNil() {
		t.Fatal("ui.Tester has no headless window field h: update tapTargets for this MyGo")
	}
	tree := h.Elem().FieldByName("access")
	if !tree.IsValid() {
		t.Fatal("headless window has no access tree: update tapTargets for this MyGo")
	}
	if tree.IsNil() {
		return nil
	}
	nodes := tree.Elem().FieldByName("Nodes")
	type box struct{ x, y, w, h float64 }
	rect := func(n reflect.Value) box {
		b := n.FieldByName("Bounds")
		return box{b.FieldByName("X").Float(), b.FieldByName("Y").Float(), b.FieldByName("W").Float(), b.FieldByName("H").Float()}
	}
	boxes := make([]box, nodes.Len())
	for i := range nodes.Len() {
		boxes[i] = rect(nodes.Index(i))
	}
	var out []tapTarget
	for i := range nodes.Len() {
		n := nodes.Index(i)
		if n.FieldByName("Actions").Uint()&accessActionPress == 0 {
			continue
		}
		states := n.FieldByName("States").Uint()
		r := boxes[i]
		if states&(accessStateOff|accessStateDisable) != 0 || r.w < 1 || r.h < 1 {
			continue
		}
		// The bounds are the visible box: an element half scrolled out
		// of a scroll area is cut at its edge, not small.
		clipped := false
		for p := int(n.FieldByName("Parent").Int()); p >= 0 && !clipped; p = int(nodes.Index(p).FieldByName("Parent").Int()) {
			if nodes.Index(p).FieldByName("Role").Uint() != accessRoleScroll {
				continue
			}
			s := boxes[p]
			const e = 0.5
			clipped = abs64(r.y-s.y) < e || abs64(r.y+r.h-s.y-s.h) < e || abs64(r.x-s.x) < e || abs64(r.x+r.w-s.x-s.w) < e
		}
		if clipped {
			continue
		}
		out = append(out, tapTarget{label: n.FieldByName("Label").String(), x: r.x, y: r.y, w: r.w, h: r.h})
	}
	return out
}

func abs64(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// smallTapTargets lists the pressable elements under 44 px either way.
func smallTapTargets(t *testing.T, tt *ui.Tester) []tapTarget {
	var out []tapTarget
	for _, target := range tapTargets(t, tt) {
		if target.w < 43.5 || target.h < 43.5 {
			out = append(out, target)
		}
	}
	return out
}

// tapAllowlist are the pressable elements a phone may keep under 44 px,
// each with its reason. Keep it short: fix the shared helper instead.
var tapAllowlist = map[string]string{}

// tapWalk visits phone pages and collects the pressable elements under
// 44 px that the allowlist does not name.
type tapWalk struct {
	t     *testing.T
	h     *harness
	small map[string]string
}

func newTapWalk(t *testing.T, h *harness) *tapWalk {
	h.tt.SetSize(390, 844)
	describeForScreenReaders(t, h.tt)
	return &tapWalk{t: t, h: h, small: map[string]string{}}
}

func (w *tapWalk) visit(name string, open func(), shows ...string) {
	t, h := w.t, w.h
	t.Helper()
	open()
	// Panels open with a scale animation: measure them at rest.
	for range 3 {
		h.tt.Advance(400 * time.Millisecond)
		h.tt.Frame()
	}
	for _, text := range shows {
		if !h.tt.HasText(text) {
			t.Fatalf("%s does not show %q, the walk would miss its rows: %q", name, text, h.tt.Texts())
		}
	}
	captureNativeUI(t, h, "b3-ponsel-"+strings.ReplaceAll(strings.ToLower(name), " ", "-")+"-390")
	if len(tapTargets(t, h.tt)) == 0 {
		t.Fatalf("%s: no pressable element found; is the access tree on?", name)
	}
	for _, s := range smallTapTargets(t, h.tt) {
		if _, ok := tapAllowlist[s.label]; ok {
			continue
		}
		if _, ok := w.small[s.label]; !ok {
			w.small[s.label] = fmt.Sprintf("%s: %q %.0f×%.0f at %.0f,%.0f", name, s.label, s.w, s.h, s.x, s.y)
		}
	}
}

func (w *tapWalk) check() {
	if len(w.small) == 0 {
		return
	}
	var lines []string
	for _, line := range w.small {
		lines = append(lines, line)
	}
	sort.Strings(lines)
	w.t.Fatalf("%d pressable elements under 44 px on a phone (fix the helper, or allowlist with a reason):\n%s", len(lines), strings.Join(lines, "\n"))
}

// The main phone routes: every pressable element is at least 44×44 px
// (audit A-05, F64), whichever helper drew it.
func TestPhoneTapTargetsAreAtLeast44(t *testing.T) {
	h, _ := c2Harness(t, false)
	a := h.app
	w := newTapWalk(t, h)
	sp := a.selectedSpace()
	loc := homeLoc()
	today := timeutil.DateOf(time.Now().In(loc))
	var tasks []api.Task
	for i, progress := range []string{api.TaskTodo, api.TaskDoing, api.TaskTodo} {
		d := today.AddDays(i)
		tasks = append(tasks, api.Task{ID: id.New(), SpaceIDs: []id.ID{sp.ID}, PeriodID: a.periodID, Version: 1, Title: fmt.Sprintf("Tugas ponsel %d", i+1), Progress: progress, MatchStatus: api.MatchNone, TimeZone: loc.String(), DeadlineDate: &d,
			Assignee: api.PersonRef{ID: a.user.ID, DisplayName: a.user.DisplayName}, Permissions: api.TaskPermissions{Progress: true}})
	}
	a.tasks.items, a.tasks.loaded = tasks, true
	a.meetings.loaded = true
	w.visit("Untukku", func() { a.router.Push(PathUntukku) }, "Tugas ponsel 1")
	for _, tab := range []string{"Beranda", "Agenda", "Anggota"} {
		w.visit("Space "+tab, func() { a.router.Push(PathSpaces); a.chrome.tab = tab })
	}
	w.visit("Space Rapat", func() { a.chrome.tab = "Rapat" }, "Rapat koordinasi Mediatek · Minggu 10")
	w.visit("Catatan", func() { a.chrome.tab = "Catatan" }, "Sen 9 Nov · 19.30")
	w.visit("Notifikasi", func() { a.chrome.notificationsOpen = true })
	a.chrome.notificationsOpen = false
	w.visit("Pengaturan", func() { a.router.Push(PathPengaturan); a.chrome.settingsDetail = false })
	w.visit("Pengaturan akun", func() { a.chrome.settingsTab = "Akun"; a.chrome.settingsDetail = true })
	w.visit("Tampilan", func() { a.chrome.settingsTab = "Tampilan"; a.chrome.settingsDetail = true })
	w.visit("Lainnya", func() { a.router.Push(PathLainnya) })

	// The board, with cards and their "⋯", from a task service.
	b := newChromeHarness(t, nil)
	f := &taskTestAPI{fakeAPI: b.api, moves: make(chan api.TaskMoveRequest, 4), items: tasks}
	b.app.api = f
	bs := testAuthorizedSpace(b.app, b.api.divisions[0])
	caps := []string{api.CapSpaceRead, api.CapMembersRead, api.CapTasksManage, api.CapTasksOwn}
	b.app.access.spaces[0].Capabilities = caps
	b.app.access.spaces[0].Roles[0].Capabilities = caps
	for i := range f.items {
		f.items[i].SpaceIDs = []id.ID{bs.ID}
	}
	wb := newTapWalk(t, b)
	wb.visit("Space Board tugas", func() {
		b.app.router.Push(PathSpaces)
		b.app.chrome.tab = "Board tugas"
		for range 3 {
			b.tt.Frame()
			b.settle()
		}
	}, "Tugas ponsel 1")
	// A phone shows one lane at a time (#108): the other lane's cards
	// are a tap on its count away.
	wb.visit("Space Board tugas, Dikerjakan", func() {
		b.click("Dikerjakan · 1")
		b.tt.Frame()
	}, "Tugas ponsel 2")
	if os.Getenv("SPACE_UI_CAPTURE_DIR") != "" {
		// The same board on a laptop, light theme: the denser desktop
		// sizes and the readable muted text (audit A-01).
		b.app.chrome.preferences.Theme = "light"
		b.tt.SetSize(1440, 900)
		b.tt.Advance(400 * time.Millisecond)
		b.tt.Frame()
		captureNativeUI(t, b, "b3-board-terang-1440")
	}
	for label, line := range wb.small {
		w.small[label] = line
	}
	w.check()
}
