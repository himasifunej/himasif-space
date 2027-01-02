//go:build !js

package main

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/himasifunej/himasif-space/internal/api"
	"github.com/himasifunej/himasif-space/internal/appui"
	"github.com/himasifunej/himasif-space/internal/id"
	"github.com/himasifunej/himasif-space/internal/island"
)

var errIslandUnavailable = errors.New("dynamic island unavailable; use OS toast")

// islandClockRoom is what the time beside Ace's eyes takes of the notch
// at rest: the eyes move left by half of it.
const islandClockRoom = 44

// islandTopGap is the island's distance from the sides of the work area,
// in DIP, as in the approved canvas. Since v3 (#127) it hangs from the top
// edge itself, as a notch.
const islandTopGap = 6

// islandIdleDestroy is how long an empty island keeps its window, when it
// does not stay on screen.
const islandIdleDestroy = 10 * time.Minute

// islandObstructionGrace is how long fullscreen must last before the island
// steps aside: a screenshot overlay or a splash screen comes and goes.
const islandObstructionGrace = 1500 * time.Millisecond

// islandFirst is the shape a window starts from, before its first frame:
// Ace at rest.
var islandFirst = islandShape(island.NotchGeometry(island.SceneIdle, false), 0)

// islandShape is the pill (width, height, radius) and the second
// activity's circle beside it (0: none), in DIP.
func islandShape(g [3]float64, bubble float64) [4]float64 {
	return [4]float64{g[0], g[1], g[2], bubble}
}

// islandEnvelope is the island's window, in DIP: room for the largest
// shape (a notice's details, 440×184) and the spring's overshoot past it.
// The window keeps this size for life; the shape moves and grows inside
// it, and the window's region follows the shape, which is all Windows shows
// of the window and all it hit-tests. 0.4.5-rc2 resized and re-centred the
// window at every frame of the spring: Windows then showed, until the
// renderer drew a frame of the new size, the old frame stretched over it
// and the part just uncovered undrawn (the glitching eyes and the box seen
// while the island expanded), and the pill's pixels moved with the
// window's rounding.
//
// Since v3 (#127) the shoulders, island.NotchShoulder each side, are inside
// the window too. Since option D (canvas de3d2b867c70) the largest shape is
// the music with its lyrics, 520×148: the window is 552×164, smaller than
// v3's 592×212.
var islandEnvelope = [2]int{520 + 2*island.NotchShoulder + 12, 164}

// islandGroupWidth is how wide a shape is: the pill, and the circle 8 DIP
// right of it.
func islandGroupWidth(g [4]float64) float64 {
	if g[3] > .5 {
		return g[0] + island.BubbleGap + g[3]
	}
	return g[0]
}

// islandOffset is where the shape starts in the window: as far along its
// room as the island is along the top of the screen (anchor 0 at the left
// edge, .5 the middle, 1 the right edge), so it grows away from the edge it
// sits at and stays centred in the middle. room is the width the "+N"
// added to Ace at rest (island.BadgeRoom, springing with the shape): it
// grows to the right, the eyes staying put, unless that would leave the
// window at the right edge.
// The shoulders keep island.NotchShoulder clear on either side.
func islandOffset(g [4]float64, room, anchor float64) float64 {
	const s = island.NotchShoulder
	free := float64(islandEnvelope[0]) - 2*s - islandGroupWidth(g)
	return s + math.Max(0, math.Min(free, math.Max(0, free+room)*anchor))
}

// islandAnchor is a saved position along the top of the screen, within
// 0 (left) and 1 (right); the middle where it is not a number.
func islandAnchor(v float64) float64 {
	if math.IsNaN(v) {
		return .5
	}
	return math.Max(0, math.Min(1, v))
}

// The island's colors, of its style (islandPaletteFor), set at the start
// of every frame on the UI thread: the pill, its eyes and text, the ring,
// the buttons. The activities keep the system's accents.
var (
	islandInk         = ui.RGB(0, 0, 0)
	islandText        = ui.RGB(245, 245, 247)
	islandMuted       = ui.RGBA(245, 245, 247, .72)
	islandRing        = ui.RGBA(255, 255, 255, .06)
	islandButton      = ui.RGB(44, 44, 46)
	islandButtonHover = ui.RGB(62, 62, 66)
	islandButtonPress = ui.RGB(78, 78, 84)
	islandPing        = ui.RGB(255, 159, 10)
	islandMeeting     = ui.RGB(48, 209, 88)
	islandMusic       = ui.RGB(10, 132, 255)
	islandOver        = ui.RGB(255, 69, 58)
)

type islandNotice struct {
	n        appui.Notice
	fallback func()
	// count is how many notices of a burst this one gathers (Notice.Group),
	// since first; latest is the last one's title.
	count  int
	first  time.Time
	latest string
}

// islandBurst is how close notices alike must come to gather into one.
const islandBurst = 10 * time.Second

// gather folds n into the queued or shown notice of its burst, if one came
// within islandBurst: "8 rapat baru". It returns the item to push (under
// the burst's tag, replacing that notice in place) and whether it did.
func (p *islandPresenter) gather(n appui.Notice, fallback func(), now time.Time) (island.Item, bool) {
	if n.Group == "" {
		return island.Item{}, false
	}
	// A burst's tag is its group and when it began: a later burst of the
	// same group is a notice of its own.
	prefix := "group:" + n.Group + "#"
	var found *island.Item
	if p.m.Current != nil && strings.HasPrefix(p.m.Current.Tag, prefix) && p.m.Closing.IsZero() {
		found = p.m.Current
	}
	for i := range p.m.Queue {
		if strings.HasPrefix(p.m.Queue[i].Tag, prefix) {
			found = &p.m.Queue[i]
		}
	}
	if found == nil || now.Sub(found.Value.(islandNotice).first) > islandBurst {
		return island.Item{}, false
	}
	x := found.Value.(islandNotice)
	x.count++
	x.latest = n.Title
	// One snooze link per delivery: a gathered notice offers none.
	x.n.Actions = nil
	if prev := x.fallback; prev != nil || fallback != nil {
		x.fallback = func() {
			if prev != nil {
				prev()
			}
			if fallback != nil {
				fallback()
			}
		}
	}
	return island.Item{Tag: found.Tag, Priority: found.Priority, Value: x}, true
}

// noticeTitle is a notice's headline: a gathered burst's count and label,
// with its Space (on the UI thread), else its own title.
func (p *islandPresenter) noticeTitle(x islandNotice) string {
	if x.count < 2 {
		return x.n.Title
	}
	t := strconv.Itoa(x.count) + " " + x.n.GroupLabel
	if p.d.app != nil {
		if name := p.d.app.SpaceName(x.n.Space); name != "" {
			t += " di " + name
		}
	}
	return t
}

// noticeBody is a gathered burst's latest title, else the notice's body.
func noticeBody(x islandNotice) string {
	if x.count < 2 {
		return x.n.Body
	}
	return "Terbaru: " + x.latest
}

// All machine access is serialized. Native window and animation fields belong
// only to MyGo's UI thread; delivery workers only enqueue and request Update.
type islandPresenter struct {
	// hold is the next offered notice's Item.Hold (offerHeld).
	hold time.Duration
	// inbox keeps what lapsed unseen (island_inbox_view_desktop.go).
	inbox inboxState
	// Only the isolated spike supplies an override, to measure rendering even
	// when this Windows session currently has Focus Assist or fullscreen on.
	environmentCheck func() bool
	// spikeLive stands in for the app's timer and Windows' media in the
	// spike, which has neither.
	spikeLive  func(time.Time) (appui.IslandTimer, bool, islandMedia, bool)
	spikeOpen  bool          // the spike holds the details open
	spikeStrip bool          // the spike holds the hover strip out
	spikeBlur  bool          // the spike tries Windows' acrylic (ace-kaca-blur)
	idleAfter  time.Duration // 0: islandIdleDestroy; the spike shortens it
	d          *desktopDevice
	mu         sync.Mutex
	m          island.Machine
	win        *mygo.Window
	// The shape (islandShape) springs toward target, the eyes' centre
	// toward eyesTarget, from start when it changed.
	geometry, velocity, start, target [4]float64
	eyes, eyesVelocity                [2]float64
	last, changed, contentChanged     time.Time
	idleSince, obstructedSince        time.Time
	region                            []islandRgnPiece // what the window's region was cut to, in pixels
	regionLast                        islandOutlineAt  // the notch the last frame drew
	// room is the width the "+N" adds to Ace at rest, springing with the
	// shape toward roomTarget from roomFrom (islandOffset).
	room, roomVelocity, roomFrom, roomTarget float64
	// tired is Ace ikut capek: its pose at rest (pose) as unread notices
	// pile up; awake whether Ace breathed last frame.
	tired island.Tired
	pose  island.Pose
	awake bool
	// anchor is where the island sits along the top of the screen (0 left,
	// 1 right), placed at; drag follows a press on the pill that moves it.
	anchor, placed float64
	// slide carries Ace to a new anchor; jelly wobbles it as it moves,
	// from its speed (prevAnchor a frame ago, moveDir its last direction);
	// motionAt is their last frame.
	slide      island.Slide
	jelly      island.Jelly
	prevAnchor float64
	moveDir    float64
	motionAt   time.Time
	drag       islandDrag
	// eyeH is the eyes' height, easing to what the moment asks for.
	eyeH float64
	// key names what the island shows (scene, details, which notice): a
	// new one fades the content in.
	key      string
	scene    island.Scene
	expanded bool
	shown    bool // the window shows a frame of this presenter's
	watching bool // a goroutine waits for fullscreen to end
	// force: the notice being offered was asked for by the user, and comes
	// up whatever Windows' state; forceUntil keeps it on screen till then.
	force       bool
	forceUntil  time.Time
	loggedState string // Windows' state last logged while hidden
	swap        bool   // the second activity was clicked: it leads
	// Ace's life: blinks and glances, the gaze after the pointer, breath.
	blink    island.Eyes
	gaze     island.Gaze
	expander island.Expander
	// today: "Hari ini" was chosen over the inbox, for as long as the
	// details stay open; todayPending opens them once the notice shown
	// has left (showToday).
	today, todayPending bool
	// pages is the opened notch's widget (Pulau Ace v3, #127); reveal
	// brings the hidden notch out as the pointer nears the top edge;
	// lift is how far up out of the window the notch is drawn (Ace's
	// eyes peeking), springing toward liftTarget.
	pages                          island.Carousel
	reveal                         island.Reveal
	lift, liftVelocity, liftTarget float64
	breath                         island.Breather
	// Option D (canvas de3d2b867c70): strip holds the one-line hover of
	// Ace at rest; actions is Aksi cepat, opened by the "+"; lyrics shows
	// the music's synced lyrics, from the mic; pressed is whether a mouse
	// button was down last frame, for a click outside; mode is the strip's
	// line, read at modeAt.
	strip       island.Reveal
	actions     island.Expander
	lyrics      bool
	pressed     bool
	mode        string
	modeAt      time.Time
	born        time.Time
	happyUntil  time.Time
	media       *islandMediaWatcher
	mediaActive bool
}

// islandDrag is a press on the pill: where the pointer and the island were
// when it began (physical pixels, an anchor), and whether it has moved far
// enough to be a drag rather than a click.
type islandDrag struct {
	on, moved bool
	x0, a0    float64
}

// islandDragSlop is how far, in physical pixels, a press moves before it
// drags the island instead of clicking it.
const islandDragSlop = 6

func (p *islandPresenter) environmentAllowed() bool {
	if p.environmentCheck != nil {
		return p.environmentCheck()
	}
	return islandEnvironmentAllowed()
}

// obstructed tells whether a fullscreen app, a game or a presentation
// covers the screen: the island hides until it ends, keeping what it shows.
// It is looser than environmentAllowed, which decides whether a new notice
// may interrupt at all.
func (p *islandPresenter) obstructed() bool {
	if p.environmentCheck != nil {
		return !p.environmentCheck()
	}
	var hwnd uintptr
	if p.win != nil {
		hwnd = p.win.NativeHandle()
	}
	return islandObstructed(hwnd)
}

// diagnose says why the island may not be seen now, "" when nothing in
// Windows keeps it away, and Windows' state for the log.
func (p *islandPresenter) diagnose() (note, state string) {
	var hwnd uintptr
	if p.win != nil {
		hwnd = p.win.NativeHandle()
	}
	return islandDiagnose(hwnd)
}

// forced tells whether the user just asked to see Ace (the onboarding,
// Munculkan Ace, Coba lagi): then Windows' busy state does not hide it.
func (p *islandPresenter) forced(now time.Time) bool { return now.Before(p.forceUntil) }

type islandNotifier struct {
	appui.Notifier
	p *islandPresenter
}

func (n islandNotifier) Present(x appui.Notice) error {
	prefs := n.p.d.notificationPrefs.Load().(devicePreferences)
	return (appui.MultiNotifier{Base: n.Notifier, Extra: []appui.NoticePresenter{n.p}, ReplaceBase: prefs.IslandReplaceToast}).Present(x)
}
func (n islandNotifier) DeniedHint() string {
	if h, ok := n.Notifier.(appui.NotifierHint); ok {
		return h.DeniedHint()
	}
	return "Periksa izin notifikasi Windows."
}

func (p *islandPresenter) Present(n appui.Notice) error {
	return p.offer(n, func() { p.reportFallback(showNoticeNotification(n.Title, n.Body, "space-"+n.Tag)) })
}

func (p *islandPresenter) reportFallback(err error) {
	if err != nil {
		p.d.win.Update(func() { p.d.app.ShowNotice("Notifikasi Windows belum muncul: " + err.Error()) })
	}
}

func (p *islandPresenter) offer(n appui.Notice, fallback func()) error {
	prefs := p.d.notificationPrefs.Load().(devicePreferences)
	switch {
	case !islandSupported() || !prefs.IslandEnabled:
		return errIslandUnavailable
	case !p.force && !p.environmentAllowed():
		_, state := p.diagnose()
		islandLogf("notice %q kept off the island: Windows does not accept interruptions (%s)", n.Kind, state)
		return errIslandUnavailable
	}
	// Hold account lock through enqueue so logout/reset cannot race a delivery.
	p.d.mu.Lock()
	if n.AccountID != "" && p.d.activeUser.String() != n.AccountID {
		p.d.mu.Unlock()
		return errIslandUnavailable
	}
	p.mu.Lock()
	if !prefs.IslandReplaceToast {
		fallback = nil
	}
	if fallback != nil && n.AccountID != "" {
		send := fallback
		fallback = func() {
			p.d.deliveryMu.Lock()
			defer p.d.deliveryMu.Unlock()
			p.d.mu.Lock()
			active := p.d.activeUser.String() == n.AccountID
			p.d.mu.Unlock()
			if active {
				send()
			}
		}
	}
	priority := 0
	switch n.Kind {
	case "ping", "meeting":
		priority = 3
	case "deadline":
		priority = 2
	case appui.NoticeDelivery, "task":
		priority = 1
	}
	now := time.Now()
	item, gathered := p.gather(n, fallback, now)
	if !gathered {
		if n.Group != "" {
			n.Tag = "group:" + n.Group + "#" + strconv.FormatInt(now.UnixNano(), 36) // the first of a possible burst
		}
		item = island.Item{Tag: n.Tag, Priority: priority, Hold: p.hold, Value: islandNotice{n: n, fallback: fallback, count: 1, first: now, latest: n.Title}}
	}
	ok := p.m.Push(item, now)
	p.mu.Unlock()
	p.d.mu.Unlock()
	if !ok {
		return errIslandUnavailable
	}
	p.d.win.Update(func() {
		p.mu.Lock()
		hasCurrent := p.m.Current != nil
		p.mu.Unlock()
		if !hasCurrent {
			return
		}
		if !p.d.notificationPrefs.Load().(devicePreferences).IslandEnabled {
			p.reset(true)
			return
		}
		p.ensureWindow()
		if p.watching && !p.forced(time.Now()) {
			return // shown when fullscreen ends.
		}
		if !p.win.IsVisible() {
			// The banner grows out of Ace at rest.
			p.forget()
			p.show()
			p.shown = true
		}
		p.win.Update(func() {})
	})
	return nil
}

func (p *islandPresenter) ensureWindow() {
	if p.media == nil {
		p.media = newIslandMediaWatcher(func() {
			p.d.win.Update(func() {
				if p.win != nil && p.win.IsVisible() {
					p.win.Update(func() {})
				}
			})
		})
	}
	if p.win != nil {
		return
	}
	p.forget()
	w, h := islandEnvelope[0], islandEnvelope[1]
	p.win = mygo.NewWindow(mygo.WindowOptions{Title: "Ace · Space", Width: w, Height: h, Hidden: true, Frameless: true, Transparent: true, AlwaysOnTop: true, SkipTaskbar: true, DisableResize: true, Panel: true, Content: ui.View(p.view)})
	islandPrepareWindow(p.win.NativeHandle())
	islandClearBackdrop(p.win.NativeHandle())
	if p.spikeBlur {
		// Only the spike tries the system's acrylic, to see on a real
		// Windows whether it stays inside the region (it did not in 0.4.4).
		islandSpikeAcrylic(p.win.NativeHandle())
	}
	p.win.OnClose(func(e *mygo.CloseEvent) {
		if !p.d.quitting {
			e.PreventDefault()
			p.reset(false)
		}
	})
}

// forget puts the shape back to Ace at rest, for a window about to show.
func (p *islandPresenter) forget() {
	p.geometry, p.velocity, p.target = islandFirst, [4]float64{}, islandFirst
	p.eyes = [2]float64{islandFirst[0] / 2, islandFirst[1] / 2}
	p.eyesVelocity = [2]float64{}
	p.key, p.scene, p.expanded, p.shown = "", island.SceneIdle, false, false
	p.contentChanged, p.last = time.Time{}, time.Time{}
	p.eyeH = 0
	p.drag = islandDrag{}
	p.region, p.regionLast = nil, islandOutlineAt{} // a new or hidden window is cut again
	p.room, p.roomVelocity, p.roomFrom, p.roomTarget = 0, 0, 0, 0
	p.tired, p.pose = island.Tired{}, island.RestPose()
	p.expander.Reset()
	p.pages.Reset()
	p.lift, p.liftVelocity, p.liftTarget = 0, 0, 0
}

// show puts the hidden window on screen, cut to its shape.
func (p *islandPresenter) show() {
	if p.win.IsVisible() {
		return
	}
	p.position()
	p.cut()
	p.win.ShowInactive()
	b := p.win.Bounds()
	islandLogf("shown at %d,%d %dx%d (anchor %.2f)", b.X, b.Y, b.Width, b.Height, p.anchor)
}

// cut fits the window's region to the shape where the island draws it
// (islandRegionFor), at the window's scale now, so a change of DPI cuts it
// again. Windows hears of it only when its pixels change.
func (p *islandPresenter) cut() {
	s := islandWindowScale(p.win.NativeHandle(), islandEnvelope[0])
	if s <= 0 {
		return
	}
	g, ox, oy := p.shape()
	now := islandOutlineAt{G: g, OX: ox, OY: oy}
	prev := p.regionLast
	if prev == (islandOutlineAt{}) {
		prev = now
	}
	p.regionLast = now
	pieces := islandRegionFor(now, prev, s)
	if slices.Equal(pieces, p.region) {
		return
	}
	islandSetRegion(p.win.NativeHandle(), pieces)
	p.region = pieces
}

// shape is the pill as drawn, and where it starts in the window (left,
// top): the geometry, stretched by the jelly about its middle, sagging and
// flattening about its bottom middle as Ace gets tired (pose), and kept
// inside the window. The region follows it, so the window never shows
// past it.
func (p *islandPresenter) shape() ([4]float64, float64, float64) {
	g := p.geometry
	ox := islandOffset(g, p.room, p.anchor)
	pose := p.pose
	if pose.SX == 0 {
		pose = island.RestPose()
	}
	sx, sy := pose.SX, pose.SY
	if p.jelly.Stretch != 0 {
		jx, jy := p.jelly.Scale()
		sx, sy = sx*jx, sy*jy
	}
	if sx == 1 && sy == 1 && pose.X == 0 && pose.Y == 0 {
		return g, ox, p.lift
	}
	w, h := g[0]*sx, math.Min(g[1]*sy, float64(islandEnvelope[1]))
	d := [4]float64{w, h, math.Min(g[2], h/2), g[3]}
	ox += (g[0]-w)/2 + pose.X
	oy := math.Max(0, math.Min(g[1]*(1-pose.SY)+pose.Y, float64(islandEnvelope[1])-h))
	return d, math.Max(0, math.Min(ox, float64(islandEnvelope[0])-islandGroupWidth(d))), oy + p.lift
}

// travel is how far, in pixels, the island goes from the left edge to the
// right one, for its speed; a guess where the screen does not say.
func (p *islandPresenter) travel() float64 {
	if t := islandTravel(p.d.win.NativeHandle(), !p.d.win.IsVisible(), islandGroupWidth(p.geometry)); t > 0 {
		return t
	}
	return 1200
}

// reset discards account content, or sends accepted content to the OS when
// settings make the island unavailable while it is visible.
func (p *islandPresenter) reset(fallback bool) {
	p.mu.Lock()
	items := append([]island.Item(nil), p.m.Queue...)
	if p.m.Current != nil {
		items = append(items, *p.m.Current)
	}
	p.m = island.Machine{}
	p.inbox.open = false
	p.mu.Unlock()
	if p.win != nil {
		p.win.Hide()
	}
	p.forget()
	p.setMediaActive(false)
	if fallback {
		for _, it := range items {
			if f := it.Value.(islandNotice).fallback; f != nil {
				go f()
			}
		}
	}
	p.scheduleIdleDestroy()
}

func (p *islandPresenter) scheduleIdleDestroy() {
	if !p.idleSince.IsZero() {
		return
	}
	p.idleSince = time.Now()
	stamp := p.idleSince
	idle := p.idleAfter
	if idle == 0 {
		idle = islandIdleDestroy
	}
	time.AfterFunc(idle, func() {
		p.d.win.Update(func() {
			p.mu.Lock()
			empty := p.m.Current == nil
			p.mu.Unlock()
			if p.idleSince != stamp {
				return
			}
			p.idleSince = time.Time{}
			prefs := p.d.notificationPrefs.Load().(devicePreferences)
			if empty && p.win != nil && !p.win.IsVisible() && !(prefs.IslandEnabled && prefs.IslandAlwaysOn) {
				p.win.Destroy()
				p.win = nil
				// The renderer's buffers are garbage now; return them to
				// Windows instead of waiting for the scavenger.
				debug.FreeOSMemory()
			}
		})
	})
}

// position puts the window at the top of the screen, at its anchor. It is
// asked when the island shows, when the displays change and while it is
// dragged, never while it changes shape.
func (p *islandPresenter) position() {
	w, h := islandEnvelope[0], islandEnvelope[1]
	p.placed = p.anchor
	if islandPosition(p.win.NativeHandle(), p.d.win.NativeHandle(), !p.d.win.IsVisible(), w, h, p.anchor) {
		return
	}
	display := mygo.Screen.DisplayMatching(p.d.win.Bounds())
	if !p.d.win.IsVisible() {
		display = mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	}
	a := display.WorkArea
	if a.Width == 0 {
		a = mygo.Screen.PrimaryDisplay().WorkArea
	}
	x, y, _, _ := islandPlace(islandRect{int32(a.X), int32(a.Y), int32(a.X + a.Width), int32(a.Y + a.Height)}, 1, w, h, p.anchor)
	p.win.SetPosition(x, y)
}

func (p *islandPresenter) refreshPosition() {
	if p.win == nil {
		return
	}
	p.position()
	p.region = nil
	p.cut()
	p.win.Update(func() {})
}

// dragFrame follows a press on the pill (held): once it has moved past
// the slop, the island slides along the top of the screen after the
// pointer, from the left edge to the right one, and keeps the place when
// it is let go. It reports whether the press moved the island, then and
// in the frame it ends, whose click it is not.
func (p *islandPresenter) dragFrame(held bool) bool {
	if !held {
		if !p.drag.on {
			return false
		}
		moved := p.drag.moved
		p.drag = islandDrag{}
		if moved {
			p.d.prefs.IslandAnchor = p.anchor
			p.d.save()
		}
		return moved
	}
	x, ok := islandCursorX()
	if !ok {
		return p.drag.moved
	}
	if !p.drag.on {
		p.drag = islandDrag{on: true, x0: x, a0: p.anchor}
		return false
	}
	if !p.drag.moved && math.Abs(x-p.drag.x0) < islandDragSlop {
		return false
	}
	p.drag.moved = true
	if travel := islandTravel(p.d.win.NativeHandle(), !p.d.win.IsVisible(), islandGroupWidth(p.geometry)); travel > 0 {
		p.anchor = islandAnchor(p.drag.a0 + (x-p.drag.x0)/travel)
	}
	if p.anchor != p.placed {
		p.position()
	}
	return true
}

func (p *islandPresenter) setMediaActive(on bool) {
	if p.mediaActive != on {
		p.mediaActive = on
		p.media.SetActive(on)
	}
}

// islandFrame is what one frame shows, read under the machine's lock and
// from the app.
type islandFrame struct {
	scene, second island.Scene
	expanded      bool
	notice        *islandNotice
	item          *island.Item
	queued        int
	inbox         int // notices kept unseen, for the account
	closing       time.Time
	until         time.Time
	timer         appui.IslandTimer
	media         islandMedia
	hasMedia      bool
	muse          appui.IslandMuse
	activity      appui.IslandActivity
	// The carousel's Aksi cepat and Hari ini, read while it is open.
	day   appui.IslandDay
	quick []appui.IslandQuick
	// open is what the opened notch shows (option D); strip, Ace at rest
	// under the pointer, one line.
	open  island.Open
	strip bool
}

func (p *islandPresenter) view(c *ui.Context) {
	// What the pill leaves out stays clear: the desktop shows through.
	c.Root().Background(ui.Transparent)
	prefs := p.d.notificationPrefs.Load().(devicePreferences)
	if !prefs.IslandEnabled {
		p.reset(true)
		return
	}
	now := c.Now()
	if !p.forced(now) && p.obstructed() {
		if p.obstructedSince.IsZero() {
			p.obstructedSince = now
		}
		if now.Sub(p.obstructedSince) >= islandObstructionGrace {
			p.suspend()
			return
		}
	} else {
		p.obstructedSince = time.Time{}
	}
	if p.born.IsZero() {
		p.born = now
	}
	reduced := prefs.IslandReduceMotion || c.Preferences().ReduceMotion
	// The saved place, unless a drag holds the island. A new one (Kiri,
	// Tengah, Kanan, "Ke tengah") slides the window there on a spring.
	mdt := islandFrameStep(p.motionAt, now)
	p.motionAt = now
	sliding := false
	if p.drag.on {
		p.slide.Jump(p.anchor)
	} else {
		target := islandAnchor(prefs.IslandAnchor)
		if !p.shown {
			p.slide.Jump(target)
		} else {
			sliding = p.slide.Step(target, mdt, now, reduced)
		}
		p.anchor = p.slide.Anchor
		if p.shown && p.anchor != p.placed {
			p.position()
		}
	}
	// Sliding or dragged, Ace wobbles like jelly with its speed; never
	// under reduced motion.
	wobbling := false
	if reduced || !p.shown {
		p.jelly = island.Jelly{}
	} else {
		speed := 0.
		if mdt > 0 && p.anchor != p.prevAnchor {
			speed = (p.anchor - p.prevAnchor) / mdt * p.travel()
			p.moveDir = math.Copysign(1, speed)
		}
		wobbling = p.jelly.Step(speed, mdt)
	}
	p.prevAnchor = p.anchor
	px, py, pointerOK := p.pointer()
	// A press that drags the island neither hovers nor opens it.
	overPill := pointerOK && !p.drag.moved && insideIsland(px, py-p.lift, [3]float64{p.geometry[0], p.geometry[1], p.geometry[2]})
	f := p.frame(c, now, prefs, overPill)
	// Notices kept unseen hold Ace on screen even without "Selalu tampil".
	if f.scene == island.SceneIdle && !prefs.IslandAlwaysOn && f.notice == nil && f.inbox == 0 {
		p.hideEmpty()
		return
	}
	p.idleSince = time.Time{}
	p.setMediaActive(prefs.IslandAlwaysOn)

	// A new scene, details opened or closed, another notice: the shape
	// moves and the content fades in.
	key := strconv.Itoa(int(f.scene)) + "/" + strconv.FormatBool(f.expanded)
	if f.expanded {
		key += "/" + strconv.Itoa(int(f.open))
	}
	if f.item != nil {
		key += "/" + f.item.Tag
	}
	if key != p.key {
		if f.scene != p.scene {
			p.expander.Reset()
		}
		p.key, p.scene, p.expanded = key, f.scene, f.expanded
		p.contentChanged = now
	}
	if p.openToday(f) {
		c.After(0)
	}
	bubble := 0.
	if f.second != island.SceneIdle {
		bubble = island.BubbleSize
	}
	// Ace at rest grows to the right with a "+N", clear of its eyes, and
	// back once the inbox is empty; tired, it sags (island.Tired).
	rest := f.scene == island.SceneIdle && !f.expanded && f.notice == nil
	geometry, room := island.NotchGeometry(f.scene, f.expanded), 0.
	if f.expanded {
		geometry = island.OpenGeometry(f.open)
	}
	if rest && f.inbox > 0 {
		geometry[0] += island.BadgeRoom
		room = island.BadgeRoom
	}
	// Between notices Ace hides at the top edge as set (Saat
	// disembunyikan): its eyes peeking, or a thin line; the pointer
	// nearing brings the notch out. Unread notices keep it out.
	hide := island.ParseHide(prefs.IslandHide)
	canHide := islandCanHide(prefs, rest, f.inbox, p.drag.on)
	near := pointerOK && p.reveal.Near(px-p.geometry[0]/2, py)
	p.reveal.Tick(now, near || overPill || !canHide)
	hidden := canHide && !p.reveal.Shown
	// Under the pointer, Ace at rest is one line (option D): its eyes, the
	// time, the mode and the "+" of Aksi cepat. It never opens a card.
	strip := p.stripFor(now, rest, hidden, near || overPill)
	f.strip = strip
	if strip {
		geometry, room = island.HoverGeometry(), 0
	}
	p.liftTarget = 0
	if hidden {
		geometry, p.liftTarget = island.HiddenGeometry(hide)
	}
	if !p.shown {
		p.lift, p.liftVelocity = p.liftTarget, 0
	}
	// Out at rest, the time beside the eyes; the strip says it itself.
	clock := rest && f.inbox == 0 && !hidden && !strip
	th := island.Thresholds(prefs.AceTiredRatio, prefs.AceTiredTop, prefs.AceTiredHeavy, prefs.AceTiredSleepy)
	pose, badge := p.tired.Frame(now, f.inbox, th, prefs.AceTired, rest, p.awake, reduced)
	p.pose = pose
	if target := islandShape(geometry, bubble); target != p.target || room != p.roomTarget || !p.shown {
		p.start, p.target, p.changed = p.geometry, target, now
		p.roomFrom, p.roomTarget = p.room, room
		if !p.shown {
			// Appearing, the island takes its shape at once.
			p.geometry, p.velocity = target, [4]float64{}
			p.room, p.roomVelocity = room, 0
			ex, ey := islandEyesAt(f, target[0]-room, target[1])
			p.eyes, p.eyesVelocity = [2]float64{ex, ey}, [2]float64{}
		}
		p.last = now
	}
	moving := p.step(now, reduced)
	p.show()
	p.shown = true

	// Ace's eyes: under the edge, peeking; left of the time.
	ex, ey := islandEyesAt(f, p.target[0]-p.roomTarget, p.target[1])
	switch {
	case hidden && p.liftTarget < 0:
		ey = (p.target[1] - p.liftTarget) / 2
	case clock:
		ex -= islandClockRoom / 2
	}
	dt := islandFrameStep(p.last, now)
	for i, t := range [2]float64{ex, ey} {
		if reduced {
			p.eyes[i], p.eyesVelocity[i] = t, 0
			continue
		}
		p.eyes[i], p.eyesVelocity[i] = island.Spring(p.eyes[i], p.eyesVelocity[i], t, dt)
		if math.Abs(p.eyes[i]-t) > .05 || math.Abs(p.eyesVelocity[i]) > .05 {
			moving = true
		} else {
			p.eyes[i], p.eyesVelocity[i] = t, 0
		}
	}
	p.last = now
	open, glance, blinkDue := p.blink.Frame(now, reduced)
	gazing := false
	if dx, dy := px-p.eyes[0], py-p.eyes[1]; !reduced && pointerOK && math.Hypot(dx, dy) < island.GazeReach {
		p.gaze.Pointer(now, dx, dy)
	} else {
		p.gaze.Away()
	}
	gazing = p.gaze.Step(now)
	gx, gy := p.gaze.X, p.gaze.Y
	if !p.gaze.Following(now) {
		switch {
		case f.scene == island.SceneTimer && !f.expanded:
			gx = 2.5 // Ace watches the clock.
		case f.scene == island.SceneIdle && !f.expanded:
			gx = glance * island.GazeMax
		}
	}
	eyeH := float64(island.EyeHeight)
	if overPill || f.scene == island.SceneNotice {
		eyeH = 16 // alert, wide, or under the pointer
	}
	if f.expanded {
		eyeH = 12 // in the card's header line
	}
	if now.Before(p.happyUntil) {
		eyeH, open = 6, 1 // happy arcs, after an action
	}
	if hidden {
		eyeH = 9 // peeking from under the edge
	}
	// Ace speaking in the onboarding has a face of its own.
	faceH, wink, down, speaking := aceFace(f.notice)
	if speaking {
		eyeH, gy = faceH, gy+down
		if faceH < island.EyeHeight {
			open = 1
		}
	}
	// The eyes widen and narrow over about 100 ms, as the pointer comes and
	// goes, rather than jumping a frame: the jump read as a glitch.
	if p.eyeH == 0 || reduced {
		p.eyeH = eyeH
	} else if d := eyeH - p.eyeH; math.Abs(d) > .05 {
		p.eyeH += d * (1 - math.Exp(-dt/.035))
		moving = true
	} else {
		p.eyeH = eyeH
	}
	eyeH = p.eyeH
	// Ace breathes while someone is about or something goes on, and sits
	// still between blinks once nothing has for a while (Breather).
	if p.gaze.Following(now) || overPill || f.notice != nil || f.expanded || f.scene != island.SceneIdle || f.second != island.SceneIdle || now.Sub(p.born) < time.Second {
		p.breath.Wake(now)
	}
	scale, bop := 1., 0.
	breathing := false
	if !reduced {
		scale, breathing = p.breath.Scale(now)
		if f.scene == island.SceneMedia && f.media.Playing {
			bop = island.Bop(now.Sub(p.born))
		}
	}

	p.awake = breathing
	alpha := float32(island.Ease((now.Sub(p.contentChanged).Seconds() - .06) / .26))
	if reduced {
		alpha = float32(math.Min(1, now.Sub(p.contentChanged).Seconds()/.15))
	}
	if !f.closing.IsZero() {
		alpha *= float32(1 - island.ExitEase(now.Sub(f.closing).Seconds()/.16))
	}
	theme := *c.Theme()
	pal := islandPaletteFor(prefs, p.spaceTheme(c))
	pal.use()
	theme.Dark = pal.dark
	theme.Text, theme.TextMuted = islandText, islandMuted
	theme.Surface, theme.SurfaceHover = islandButton, islandButtonHover
	theme.Border = islandRing
	theme.FontSize = 13
	theme.Accent, theme.AccentText = islandText, opaque(islandInk)
	c.SetTheme(&theme)

	drawn, dox, doy := p.shape()
	gw, gh, gr := float32(drawn[0]), float32(drawn[1]), float32(drawn[2])
	ox, oy := float32(dox), float32(doy)
	// The eyes stay in the middle of the stretched pill and trail the
	// motion a little.
	eyeShift := (drawn[0]-p.geometry[0])/2 + p.jelly.EyeLag(p.moveDir)
	eyeScaleY := drawn[1] / p.geometry[1]
	dragging := false
	// Hanging from the edge, the notch's top corners are square and it
	// meets the edge with concave shoulders (islandNotchCut, as the
	// window's region).
	cut := islandNotchCut(drawn, dox, doy)
	gr = float32(cut.Radius)
	radii := []float32{gr}
	if cut.Square > 0 {
		radii = []float32{0, 0, gr, gr}
	}
	ink := tiredInk(islandInk, pose.Warm)
	ui.Box(c).Fill().Children(func() {
		// The notch and its shoulders are one shape (islandNotchBody); the
		// pill above it, clear, clips what is in it and takes the pointer.
		islandNotchBody(c, ox, oy, gw, gh, cut, ink)
		pill := ui.Box(c).Absolute().Left(ox).Top(oy).Size(gw, gh).Radius(radii...).Clip()
		_ = pill.Hovered() // enter/leave redraw without a timer
		_, _, held := pill.Dragged()
		dragged := p.dragFrame(held)
		dragging = p.drag.on
		clicked := pill.Clicked() && !dragged
		islandChildHit = false
		pill.Children(func() {
			// Kaca reads as glass without the system's blur: a soft light
			// sheen over the top half, under a light edge (the ring).
			if prefs.IslandTheme == islandThemeGlass {
				top := gr
				if cut.Square > 0 {
					top = 0
				}
				ui.Box(c.Key("sheen")).Absolute().Left(0).Top(0).Size(gw, gh*.5).Radius(top, top, 0, 0).Background(ui.RGBA(255, 255, 255, .09))
			}
			// The eyes: two capsules, nodding to music, blinking, looking.
			// Tired, the lids drop and slant and the eyes look down.
			open = math.Min(open, 1-pose.Close)
			h := float32(math.Max(1.4, eyeH*open*scale*pose.Pop))
			w := float32(island.EyeWidth * scale * pose.Pop)
			cy := float32((p.eyes[1]+gy+bop)*eyeScaleY + pose.EyeY)
			for _, side := range [2]float64{-1, 1} {
				if gh < 12 {
					break // a thin line: no room for eyes
				}
				cx := float32(p.eyes[0] + side*(island.EyePair-island.EyeWidth)/2*scale + gx + eyeShift + pose.GlanceX)
				h := h
				if wink && side < 0 {
					h = 1.4
				}
				tiredEye(c, cx, cy, w, h, float32(pose.Lid), float32(-side*pose.Angle))
			}
			if rest && !strip {
				tiredParticles(c, pose, float32(p.eyes[0]+eyeShift), gw, gh)
			}
			if clock {
				ui.Box(c.Key("clock")).Absolute().Left(float32(p.eyes[0]+eyeShift) + island.EyePair/2 + 8).Top(0).Height(gh).Center().Opacity(alpha).Children(func() {
					ui.Text(c, islandClock(now)).FontSize(13).FontWeight(600).FontFeatures("tnum").TextColor(islandMuted)
				})
			}
			p.content(c, f, now, alpha, reduced)
			if rest && !strip {
				inboxBadge(c, badge, gw, gh, pose)
			}
		})
		// A button in the pill (the "+", the mic, an action) is not a
		// click on the island.
		if clicked && !islandChildHit {
			p.click(now, f)
			c.After(0)
		}
		if p.geometry[3] > 1 {
			b := float32(p.geometry[3])
			dot := ui.ButtonBase(c).Absolute().Left(ox+gw+island.BubbleGap).Top(0).Size(b, b).Radius(b / 2).Background(islandInk).Clip().Center() // no ring: the region cuts inside it
			dot.Label(map[island.Scene]string{island.SceneTimer: "Timer rapat", island.SceneMedia: "Musik"}[f.second])
			if dot.Clicked() {
				p.swap = !p.swap
				c.After(0)
			}
			dot.Children(func() { p.mini(c, f, now, float32(p.geometry[3]/island.BubbleSize), reduced) })
		}
	})

	// A click anywhere outside the opened card closes it (option D).
	pressedNow := islandMouseDown()
	if pressedNow && !p.pressed && pointerOK && !overPill && f.expanded && !p.spikeOpen {
		p.closeOutside(now)
		c.After(0)
	}
	p.pressed = pressedNow

	// Frames: none between motions. Fullscreen, the pointer's reach and
	// what the app shows are checked every 500 ms; awake, Ace breathes at
	// 12 frames a second; motion, fades, blinks and the music's wave ask
	// for more while they last.
	next := 500 * time.Millisecond
	if breathing {
		next = 83 * time.Millisecond
	}
	next = min(next, max(time.Millisecond, blinkDue.Sub(now)))
	if p.gaze.Following(now) {
		next = min(next, max(time.Millisecond, p.gaze.RestsAt().Sub(now)))
	}
	if f.notice != nil {
		switch {
		case overPill && !f.expanded:
			next = min(next, 50*time.Millisecond)
		case f.expanded && !overPill:
			next = min(next, 100*time.Millisecond)
		case !f.expanded:
			next = min(next, max(time.Millisecond, f.until.Sub(now)))
		}
	} else if overPill || f.expanded {
		next = min(next, 50*time.Millisecond) // the expander's dwell and leave
	}
	if f.scene == island.SceneTimer || f.second == island.SceneTimer {
		next = min(next, time.Second-time.Duration(now.Nanosecond()))
	}
	if !reduced && (f.scene == island.SceneMedia || f.second == island.SceneMedia) && f.media.Playing {
		next = min(next, 66*time.Millisecond)
	}
	if d := p.tired.Next(now, breathing, reduced); d > 0 {
		next = min(next, d)
	}
	// Hidden, the pointer's nearing is looked for more often; out, the
	// notch hides once the pointer has been away for island.RevealHold.
	if canHide && !p.reveal.Shown {
		next = min(next, 150*time.Millisecond)
	}
	if t := p.reveal.HidesAt(); !t.IsZero() {
		next = min(next, max(time.Millisecond, t.Sub(now)))
	}
	if t := p.strip.HidesAt(); !t.IsZero() {
		next = min(next, max(time.Millisecond, t.Sub(now)))
	}
	switch {
	case f.scene == island.SceneMuse && !reduced:
		next = min(next, 100*time.Millisecond) // the ring running out
	case f.scene == island.SceneMuse:
		next = min(next, time.Second)
	case (f.scene == island.SceneSync || f.scene == island.SceneUpload) && !reduced:
		next = min(next, 66*time.Millisecond)
	}
	if moving || gazing || alpha < 1 || !f.closing.IsZero() || open < 1 || now.Before(p.happyUntil) || dragging || sliding || wobbling {
		next = 16 * time.Millisecond
	}
	c.After(p.obstructionDeadline(now, next))
}

// frame reads what the island shows: the notice first, else the live
// activities (the meeting timer, then music), else Ace at rest.
func (p *islandPresenter) frame(c *ui.Context, now time.Time, prefs devicePreferences, overPill bool) islandFrame {
	var f islandFrame
	// What goes on, first first: Muse's last action while it can be
	// undone, the meeting timer, a sync or an upload, music (#127).
	var museOK, timerOK, actOK, mediaOK bool
	if p.spikeLive != nil {
		var t appui.IslandTimer
		var m islandMedia
		t, timerOK, m, mediaOK = p.spikeLive(now)
		if timerOK {
			f.timer = t
		}
		if mediaOK {
			f.media = m
		}
	} else if prefs.IslandAlwaysOn {
		if p.d.app != nil {
			f.muse, museOK = p.d.app.IslandMuse(now, island.MuseUndo)
			f.timer, timerOK = p.d.app.IslandTimer(now)
			f.activity, actOK = p.d.app.IslandActivity()
		}
		if m, ok := p.media.Current(); ok && m.Shown(now) {
			f.media, mediaOK = m, true
		}
	}
	f.hasMedia = mediaOK
	if !timerOK || !mediaOK {
		p.swap = false
	}
	activity := ""
	if actOK {
		activity = f.activity.Kind
	}
	live := islandLive(museOK, timerOK, activity, mediaOK, p.swap)
	account := p.account() // before p.mu: offer takes p.d.mu, then p.mu
	p.mu.Lock()
	p.m.Tick(now, overPill || p.spikeOpen, false, c.Shortcut(0, ui.KeyEscape))
	p.keepLapsed(now)
	f.inbox = p.inboxCount(account)
	if it := p.m.Current; it != nil {
		x := it.Value.(islandNotice)
		f.scene, f.notice, f.item = island.SceneNotice, &x, it
		f.expanded = p.m.State == island.Expanded
		f.queued, f.closing, f.until = len(p.m.Queue), p.m.Closing, p.m.Until
	}
	p.mu.Unlock()
	switch {
	case f.notice != nil:
		f.second = islandSecond(live, 0)
	case len(live) > 0:
		f.scene = live[0]
		f.second = islandSecond(live, 1)
	}
	if f.notice == nil {
		if f.scene != p.scene {
			p.expander.Reset()
		}
		p.expander.Tick(now, overPill, false)
		if !p.expander.Expanded && !p.spikeOpen {
			p.today = false
			p.lyrics = false
			p.pages.Reset()
		}
		p.actions.Tick(now, overPill, false)
		f.expanded = p.expander.Expanded || p.actions.Expanded || p.spikeOpen
		// Unread first (owner's rc.2/rc.3 report: "+1" led to Hari ini).
		// Ace at rest opens its details after 300 ms under the pointer,
		// before a click can land, and those details were the day's,
		// with the "+N" hidden: details opened at rest with notices
		// waiting are the inbox, unless Hari ini was chosen from it.
		if f.scene == island.SceneIdle && p.expander.Expanded && f.inbox > 0 && !p.today && !p.spikeOpen {
			p.mu.Lock()
			if p.openInbox(now, account) {
				it := p.m.Current
				x := it.Value.(islandNotice)
				f.scene, f.notice, f.item, f.expanded = island.SceneNotice, &x, it, true
				f.queued, f.closing, f.until = len(p.m.Queue), p.m.Closing, p.m.Until
				f.second = island.SceneIdle
				p.expander.Reset()
			}
			p.mu.Unlock()
		}
	}
	if f.notice != nil {
		p.actions.Reset() // a notice takes the island
	}
	if f.expanded {
		f.second = island.SceneIdle // the details take the island
		switch {
		case f.notice == nil && p.d.app != nil:
			f.day, f.quick = p.d.app.IslandDay(now), p.d.app.IslandQuickActions()
		case f.notice == nil && p.spikeLive != nil:
			f.day, f.quick = spikeDay(), spikeQuick()
		}
		f.open = p.openOf(f)
	}
	return f
}

// openOf is what the opened notch shows (option D): a notice's details,
// Aksi cepat, the timer's, the music (with its lyrics) or Hari ini.
func (p *islandPresenter) openOf(f islandFrame) island.Open {
	switch {
	case f.notice != nil:
		return island.OpenDetails
	case p.actions.Expanded:
		return island.OpenActions
	case f.scene == island.SceneTimer:
		return island.OpenTimer
	}
	if p.pages.Page(island.Pages(f.hasMedia)) == island.PageMusic {
		if p.lyrics {
			return island.OpenLyrics
		}
		return island.OpenMusic
	}
	return island.OpenCard
}

// stripFor tells whether Ace at rest shows its hover strip (option D): out
// under the pointer, unless dragged, and for island.RevealHold after it.
func (p *islandPresenter) stripFor(now time.Time, rest, hidden, pointer bool) bool {
	p.strip.Tick(now, rest && !p.drag.on && (pointer || p.spikeStrip))
	return rest && !hidden && p.strip.Shown
}

// islandEyesAt is where Ace's eyes go in a w×h shape: in the header line
// of an opened card, at the start of the hover strip, else as island.EyesAt.
func islandEyesAt(f islandFrame, w, h float64) (float64, float64) {
	switch {
	case f.expanded:
		return 16 + island.EyePair/2, 17
	case f.strip:
		return 14 + island.EyePair/2, h / 2
	}
	return island.EyesAt(f.scene, f.expanded, w, h)
}

// openActions opens Aksi cepat (the "+"), in place of the card.
func (p *islandPresenter) openActions() {
	p.expander.Reset()
	p.lyrics = false
	p.actions.Open()
}

// closeOutside closes what is opened, a click having landed outside it.
func (p *islandPresenter) closeOutside(now time.Time) {
	p.actions.Outside()
	p.expander.Outside()
	p.lyrics = false
	p.mu.Lock()
	p.m.Outside(now)
	p.mu.Unlock()
}

// click opens or closes the details: a notice's through its machine.
func (p *islandPresenter) click(now time.Time, f islandFrame) {
	if f.notice != nil {
		p.mu.Lock()
		p.m.Tick(now, true, true, false)
		p.mu.Unlock()
		return
	}
	if p.actions.Expanded {
		return // Aksi cepat closes with its X or a click outside
	}
	// Ace at rest with notices kept: the newest opens, to page through;
	// a click on Hari ini, chosen over them, closes it.
	account := p.account()
	p.mu.Lock()
	opened := !f.expanded && f.inbox > 0 && p.openInbox(now, account)
	p.mu.Unlock()
	if opened {
		p.today = false
		return
	}
	p.expander.Tick(now, true, true)
}

// showToday is the inbox's "Hari ini": the notice shown goes back to the
// inbox, unread, and the day's details open in its place.
func (p *islandPresenter) showToday() {
	p.mu.Lock()
	p.inbox.open = false
	p.m.Dismiss(time.Now())
	p.mu.Unlock()
	p.todayPending = true
	p.redraw()
}

// openToday opens the day's details asked for by showToday, once the
// notice shown has left; it reports whether it did.
func (p *islandPresenter) openToday(f islandFrame) bool {
	if !p.todayPending || f.notice != nil {
		return false
	}
	p.todayPending, p.today = false, true
	p.expander.Open()
	p.pages.Go(island.PageToday)
	return true
}

// redraw asks the island for a frame.
func (p *islandPresenter) redraw() {
	if p.win != nil {
		p.win.Update(func() {})
	}
}

// showInbox is Hari ini's "Kabar": back to the notices waiting.
func (p *islandPresenter) showInbox() {
	account := p.account()
	p.mu.Lock()
	if p.openInbox(time.Now(), account) {
		p.today = false
		p.expander.Reset()
	}
	p.mu.Unlock()
	p.redraw()
}

// pointer is where the pointer is from the pill's top left, in DIP.
func (p *islandPresenter) pointer() (float64, float64, bool) {
	ox := islandOffset(p.geometry, p.room, p.anchor)
	if x, y, ok := islandPointer(p.win.NativeHandle(), float64(islandEnvelope[0]), float64(islandEnvelope[1])); ok {
		return x - ox, y, true
	}
	point := mygo.Screen.CursorScreenPoint()
	b := p.win.Bounds()
	return float64(point.X-b.X) - ox, float64(point.Y - b.Y), true
}

// obstructionDeadline brings the next frame forward to when fullscreen,
// still on, has lasted its grace.
func (p *islandPresenter) obstructionDeadline(now time.Time, next time.Duration) time.Duration {
	if p.obstructedSince.IsZero() {
		return next
	}
	return max(time.Millisecond, min(next, p.obstructedSince.Add(islandObstructionGrace).Sub(now)))
}

// step advances the shape a frame, cuts the window's region to it, and
// tells whether it still moves. The window itself stays as it is.
func (p *islandPresenter) step(now time.Time, reduced bool) bool {
	dt := islandFrameStep(p.last, now)
	moving := false
	for i := range p.geometry {
		if reduced {
			q := island.Ease(now.Sub(p.changed).Seconds() / .18)
			p.geometry[i] = p.start[i] + (p.target[i]-p.start[i])*q
			p.velocity[i] = 0
		} else {
			p.geometry[i], p.velocity[i] = island.Spring(p.geometry[i], p.velocity[i], p.target[i], dt)
		}
		if math.Abs(p.geometry[i]-p.target[i]) > .1 || math.Abs(p.velocity[i]) > .1 {
			moving = true
		} else {
			p.geometry[i] = p.target[i]
			p.velocity[i] = 0
		}
	}
	if reduced {
		q := island.Ease(now.Sub(p.changed).Seconds() / .18)
		p.room, p.roomVelocity = p.roomFrom+(p.roomTarget-p.roomFrom)*q, 0
	} else {
		p.room, p.roomVelocity = island.Spring(p.room, p.roomVelocity, p.roomTarget, dt)
	}
	if math.Abs(p.room-p.roomTarget) > .1 || math.Abs(p.roomVelocity) > .1 {
		moving = true
	} else {
		p.room, p.roomVelocity = p.roomTarget, 0
	}
	p.room = math.Max(0, math.Min(p.room, island.BadgeRoom))
	if reduced {
		p.lift, p.liftVelocity = p.liftTarget, 0
	} else {
		p.lift, p.liftVelocity = island.Spring(p.lift, p.liftVelocity, p.liftTarget, dt)
	}
	if math.Abs(p.lift-p.liftTarget) > .1 || math.Abs(p.liftVelocity) > .1 {
		moving = true
	} else {
		p.lift, p.liftVelocity = p.liftTarget, 0
	}
	p.geometry[3] = math.Max(0, p.geometry[3])
	// The spring's overshoot stays within the window.
	p.geometry[0] = math.Min(p.geometry[0], float64(islandEnvelope[0]))
	p.geometry[1] = math.Min(p.geometry[1], float64(islandEnvelope[1]))
	if p.win != nil && p.win.IsVisible() {
		p.cut()
	}
	return moving
}

// wake puts Ace on screen when "Selalu tampil" is on: at start, and when
// the setting is turned on.
func (p *islandPresenter) wake() {
	p.d.win.Update(p.resume)
}

// suspend hides the island while fullscreen lasts, keeping its queue, and
// brings it back when fullscreen ends. The wait polls Windows from a
// goroutine, once a second, and draws nothing meanwhile.
func (p *islandPresenter) suspend() {
	p.obstructedSince = time.Time{}
	if _, state := p.diagnose(); state != p.loggedState {
		p.loggedState = state
		islandLogf("hidden while Windows is busy (%s)", state)
	}
	if p.win != nil && p.win.IsVisible() {
		p.win.Hide()
	}
	p.shown = false
	p.setMediaActive(false)
	if p.watching {
		return
	}
	p.watching = true
	go func() {
		for {
			time.Sleep(time.Second)
			if !p.d.notificationPrefs.Load().(devicePreferences).IslandEnabled || !p.obstructed() {
				break
			}
		}
		p.d.win.Update(func() {
			p.watching = false
			p.loggedState = ""
			islandLogf("Windows is free again: back on screen")
			p.resume()
		})
	}()
}

// resume shows the island again with what it held; a banner gets its full
// time back. Off, or with nothing to show, it stays hidden.
func (p *islandPresenter) resume() {
	if p.watching {
		return
	}
	prefs := p.d.notificationPrefs.Load().(devicePreferences)
	if !prefs.IslandEnabled || !islandSupported() && p.environmentCheck == nil {
		return
	}
	p.mu.Lock()
	has := p.m.Current != nil
	if has && p.m.State == island.Banner {
		p.m.Until = time.Now().Add(island.BannerDuration)
	}
	p.mu.Unlock()
	if !has && !prefs.IslandAlwaysOn {
		return
	}
	created := p.win == nil
	p.ensureWindow()
	if created {
		islandLogf("window made for Ace at rest (always on %v)", prefs.IslandAlwaysOn)
	}
	if !p.win.IsVisible() {
		p.forget()
		p.show()
	}
	p.win.Update(func() {})
}

func (p *islandPresenter) hideEmpty() {
	p.win.Hide()
	p.forget()
	p.setMediaActive(false)
	p.scheduleIdleDestroy()
}

// content is what the pill shows beside the eyes: a notice, the meeting
// timer, the music, or the day at rest, compact or in detail.
func (p *islandPresenter) content(c *ui.Context, f islandFrame, now time.Time, alpha float32, reduced bool) {
	gw, gh := float32(p.geometry[0]), float32(p.geometry[1])
	left := float32(island.ContentLeft(f.scene, f.expanded))
	interactive := f.closing.IsZero() && alpha > .5
	box := ui.Box(c).Absolute().Left(left).Top(0).Width(max(0, gw-left-16)).Height(gh).Opacity(alpha)
	switch {
	case f.expanded:
		// The card (option D): its header line starts after Ace's eyes.
		box = ui.Box(c).Absolute().Left(14).Top(8).Width(max(0, gw-28)).Height(max(0, gh-16)).Opacity(alpha)
	case f.strip:
		box = ui.Box(c).Absolute().Left(52).Top(0).Width(max(0, gw-56)).Height(gh).Opacity(alpha)
	case f.scene == island.SceneMedia:
		box = ui.Box(c).Absolute().Left(left).Top(0).Width(max(0, gw-left-5)).Height(gh).Opacity(alpha)
	}
	// The content rises into place as it fades in. No blur: MyGo draws a
	// blurred element into a bitmap of its own, sized in steps of 64 px as
	// the pill grows, and the text and icons jumped as the blur ended and
	// they were drawn directly again.
	if !reduced && alpha < 1 {
		box.Translate(0, -4*(1-alpha))
	}
	if !interactive {
		box.Disabled(true)
	}
	box.Children(func() {
		switch {
		case f.scene == island.SceneNotice && f.expanded:
			p.noticeDetails(c, *f.notice, f.queued)
		case f.expanded && f.open == island.OpenActions:
			p.actionsWidget(c, f, now)
		case f.expanded && f.open == island.OpenLyrics:
			p.lyricsCard(c, f.media, now, reduced)
		case f.strip:
			p.stripLine(c, f, now)
		case f.scene == island.SceneNotice && f.notice.n.Kind == appui.NoticeAce:
			// Ace speaks: its line, one line (option D); the click opens it.
			ui.Row(c).Fill().AlignItems(ui.Center).Children(func() {
				ui.Text(c, f.notice.n.Body).FontSize(13).MaxLines(1).Grow(1).MinWidth(0)
			})
		case f.scene == island.SceneNotice:
			// Every notice is one line (option D): its kind, its title and
			// body, the count waiting. A click opens the details.
			ui.Row(c).Fill().AlignItems(ui.Center).Gap(8).Children(func() {
				islandKindIcon(c, f.notice.n.Kind, 16)
				ui.Text(c, p.noticeTitle(*f.notice)).FontSize(13).FontWeight(600).MaxLines(1).Shrink(0).MaxWidth(190)
				ui.Text(c, "· "+noticeBody(*f.notice)).FontSize(13).MaxLines(1).Grow(1).MinWidth(0).TextColor(islandMuted)
				switch {
				case f.queued > 0:
					islandCount(c, f.queued)
				case f.inbox > 1:
					islandCount(c, f.inbox-1)
				}
			})
		case f.scene == island.SceneTimer && f.expanded:
			p.timerDetails(c, f.timer)
		case f.scene == island.SceneTimer:
			ui.Row(c).Fill().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, f.timer.Title).FontSize(13).MaxLines(1).Grow(1).MinWidth(0).TextColor(islandMuted)
				ui.Text(c, f.timer.Clock).FontSize(14).FontWeight(600).FontFeatures("tnum").TextColor(islandTimerColor(f.timer))
			})
		case f.scene == island.SceneMuse:
			p.museCard(c, f.muse, now)
		case f.scene == island.SceneSync || f.scene == island.SceneUpload:
			p.activity(c, f.activity, now, reduced)
		case f.scene == island.SceneMedia && f.expanded:
			p.carousel(c, f, now, reduced)
		case f.scene == island.SceneMedia:
			// The music, one line: the lyric being sung (or the song), the
			// wave, and the karaoke mic to the lyrics.
			ui.Row(c).Fill().AlignItems(ui.Center).Gap(9).Children(func() {
				ui.Text(c, islandMediaLine(f.media, p.lyricsOf(f.media), now)).FontSize(13).MaxLines(1).Grow(1).MinWidth(0)
				islandWave(c, now, f.media.Playing && !reduced, 1)
				if p.islandMic(c, false, 28) {
					p.expander.Open()
					p.pages.Go(island.PageMusic)
					p.lyrics = true
				}
			})
		case f.expanded:
			p.carousel(c, f, now, reduced)
		}
	})
}

// mini is the second activity in its circle: the music's wave, or the
// meeting's timer glyph.
func (p *islandPresenter) mini(c *ui.Context, f islandFrame, now time.Time, scale float32, reduced bool) {
	box := ui.Box(c).Opacity(min(1, scale)).Scale(.8*scale, .8*scale)
	box.Children(func() {
		switch f.second {
		case island.SceneMedia:
			islandWave(c, now, f.media.Playing && !reduced, 1)
		case island.SceneTimer:
			ui.Icon(c, islandIcons["timer"]).Size(20, 20).TextColor(islandTimerColor(f.timer))
		}
	})
}

func islandTimerColor(t appui.IslandTimer) ui.Color {
	switch {
	case t.Paused:
		return islandMuted
	case t.Over:
		return islandOver
	}
	return islandMeeting
}

// islandWave is the music's five bars, moving while it plays.
func islandWave(c *ui.Context, now time.Time, playing bool, scale float32) {
	ui.Row(c).Height(16 * scale).AlignItems(ui.Center).Gap(2 * scale).Children(func() {
		for i := range 5 {
			h := .3
			if playing {
				h = island.Wave(time.Duration(now.UnixNano()), i)
			}
			ui.Box(c).Size(3*scale, float32(16*h)*scale).Radius(1.5 * scale).Background(islandMusic)
		}
	})
}

// islandAction is a round button of the details; primary is white.
func (p *islandPresenter) islandAction(c *ui.Context, label string, icon *ui.SVG, primary bool) bool {
	b := ui.ButtonBase(c.Key("island-"+label)).Label(label).Height(26).Radius(13).Padding(0, 10).Gap(6)
	bg, fg, ring := islandActionColors(primary, b.Hovered(), b.Pressed())
	// The style's own shades, eased, and a ring of its text color for the
	// keyboard: MyGo's ring is Space's accent, foreign on Hitam or Kaca.
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond})).FocusRing(false)
	if b.FocusVisible() {
		b.Border(2, ring)
	}
	if icon != nil {
		b.MinWidth(26).Padding(0, 6)
	}
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(14, 14).TextColor(fg)
		} else {
			ui.Text(c, label).FontSize(12).TextColor(fg)
		}
	})
	if b.Clicked() {
		islandChildHit = true
		p.happyUntil = time.Now().Add(420 * time.Millisecond)
		return true
	}
	return false
}

// islandActionColors are an island button's background, text and focus
// ring at rest, hovered or pressed, in the colors of the island's style:
// the primary (light on a dark pill, dark on a light one) darkens toward
// the pill as it is pressed; the others lighten on a dark pill and darken
// on a light one.
func islandActionColors(primary, hovered, pressed bool) (bg, fg, ring ui.Color) {
	if primary {
		bg, fg = islandText, opaque(islandInk)
		switch {
		case pressed:
			bg = islandMix(islandText, opaque(islandInk), .22)
		case hovered:
			bg = islandMix(islandText, opaque(islandInk), .1)
		}
		return bg, fg, islandMix(islandText, opaque(islandInk), .5)
	}
	bg, fg = islandButton, islandText
	switch {
	case pressed:
		bg = islandButtonPress
	case hovered:
		bg = islandButtonHover
	}
	return bg, fg, ui.RGBA(islandText.R, islandText.G, islandText.B, .6)
}

// islandLink is a small text button of the details, aside.
func islandLink(c *ui.Context, label string) bool {
	b := ui.ButtonBase(c.Key("island-link-"+label)).Label(label).Padding(2, 8).Radius(10).Shrink(0).FocusRing(false)
	fg := islandMuted
	if b.Hovered() || b.FocusVisible() {
		b.Background(islandButton)
		fg = islandText
	}
	if b.Pressed() {
		b.Background(islandButtonPress)
	}
	b.Children(func() { ui.Text(c, label).FontSize(11.5).TextColor(fg).MaxLines(1) })
	if b.Clicked() {
		islandChildHit = true
		return true
	}
	return false
}

// noticeDetails is a notice opened (option D, A's card, 440×116): a header
// line after Ace's eyes (its kind, the count, the inbox's pager), the
// title, the body in a line (Ace's own words in two), and the actions.
func (p *islandPresenter) noticeDetails(c *ui.Context, x islandNotice, queued int) {
	inbox := p.inboxShowing(x.n.Tag)
	ace := x.n.Kind == appui.NoticeAce
	ui.Column(c).Fill().Gap(4).Children(func() {
		ui.Row(c).FillWidth().Height(18).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(island.EyePair + 10).Shrink(0)
			islandKindIcon(c, x.n.Kind, 12)
			ui.Text(c, islandKindLabel(x.n.Kind)).FontSize(12).FontWeight(500).MaxLines(1).Grow(1).MinWidth(0).TextColor(islandMuted)
			if queued > 0 {
				islandCount(c, queued)
			}
			p.inboxPager(c, x)
			// From the inbox, each notice can be marked read on its own.
			if inbox && p.islandArrow(c, "Tandai dibaca", islandIcons["close"]) {
				p.readInApp([]string{x.n.Tag})
				p.dismiss()
			}
		})
		if !ace {
			ui.Text(c, p.noticeTitle(x)).FontSize(14).FontWeight(600).MaxLines(1)
			ui.Text(c, noticeBody(x)).FontSize(12.5).MaxLines(1).TextColor(islandMuted)
		} else {
			ui.Text(c, noticeBody(x)).FontSize(13).LineHeight(1.3).MaxLines(2)
		}
		ui.Box(c).Grow(1)
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			open := x.n.OpenLabel
			if open == "" {
				open = "Buka"
			}
			if x.count > 1 && x.n.Kind == "meeting" {
				open = "Buka Rapat"
			}
			if p.islandAction(c, open, nil, true) {
				p.act(x.n.Link)
				p.dismiss()
			}
			for _, a := range x.n.Actions {
				if p.islandAction(c, a.Label, nil, false) {
					p.act(a.Link)
					p.dismiss()
				}
			}
			// Two actions already fill the row; the second (Nanti) closes too.
			if !inbox && len(x.n.Actions) < 2 && p.islandAction(c, "Tutup", islandIcons["close"], false) {
				p.dismiss()
			}
			ui.Box(c).Grow(1)
			// In the inbox: the day instead, or all read at once. With more
			// queued, all of them can go: small, aside.
			switch {
			case inbox:
				if islandLink(c, "Hari ini") {
					p.showToday()
				}
				if islandLink(c, "Tandai semua dibaca") {
					p.dismissAll()
				}
			case queued > 0:
				if islandLink(c, "Tutup semua") {
					p.dismissAll()
				}
			}
		})
	})
}

func (p *islandPresenter) timerDetails(c *ui.Context, t appui.IslandTimer) {
	ui.Column(c).Fill().Gap(6).Children(func() {
		ui.Row(c).FillWidth().Height(18).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(island.EyePair + 10).Shrink(0)
			where := " · timer bersama"
			if t.Meeting == id.Nil {
				where = " · timer"
			}
			ui.Text(c, t.Title+where).FontSize(12).FontWeight(500).MaxLines(1).Grow(1).MinWidth(0).TextColor(islandMuted)
		})
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, t.Clock).FontSize(22).FontWeight(600).FontFeatures("tnum").MaxLines(1).TextColor(islandTimerColor(t))
			note := t.Agenda
			if t.Paused {
				note = "Dijeda"
			}
			ui.Text(c, note).FontSize(12).MaxLines(1).Grow(1).MinWidth(0).TextColor(islandMuted)
			if t.Control {
				label, icon, action := "Jeda", islandIcons["pause"], api.TimerPause
				if t.Paused {
					label, icon, action = "Lanjutkan", islandIcons["play"], api.TimerResume
				}
				if p.islandAction(c, label, icon, false) {
					p.d.app.IslandTimerAct(t.Meeting, action)
				}
			}
			// Open goes where the timer runs: the meeting, or the note.
			open := "Notulen"
			if t.Meeting == id.Nil {
				open = "Catatan"
			}
			if p.islandAction(c, open, nil, true) {
				p.d.win.Update(func() {
					p.d.win.Show()
					p.d.win.Focus()
					p.d.app.IslandOpenTimer(t)
				})
			}
		})
	})
}

// mediaDetails is the music's card under the carousel's header (option D,
// 440×140): the song, its progress, and the controls with the karaoke mic,
// which turns the lyrics on.
func (p *islandPresenter) mediaDetails(c *ui.Context, m islandMedia, now time.Time, reduced bool) {
	ui.Column(c).FillWidth().Gap(5).Children(func() {
		islandSong(c, m, 36)
		islandProgress(c, m, now)
		ui.Row(c).FillWidth().Height(26).Gap(14).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			if p.islandMic(c, false, 26) {
				p.lyrics = true
			}
			p.mediaControls(c, m)
			ui.Box(c).Width(26) // the mic's room on the other side
		})
	})
}

// islandSong is the song: its cover (Windows gives none: the note), title
// and who plays it.
func islandSong(c *ui.Context, m islandMedia, size float32) {
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(size, size).Radius(8).Shrink(0).Background(ui.RGB(58, 58, 60)).Center().Children(func() {
			ui.Icon(c, islandIcons["music"]).Size(size*.42, size*.42).TextColor(islandText)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, m.Title).FontSize(13).FontWeight(600).MaxLines(1)
			by := m.Artist
			if m.App != "" {
				if by != "" {
					by += " · "
				}
				by += m.App
			}
			ui.Text(c, by).FontSize(12).MaxLines(1).TextColor(islandMuted)
		})
	})
}

// islandProgress is the place in the song, with the time played and left.
func islandProgress(c *ui.Context, m islandMedia, now time.Time) {
	q := m.Progress(now)
	if q < 0 {
		return
	}
	at := m.positionAt(now)
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, islandMinutes(at)).FontSize(10.5).FontFeatures("tnum").TextColor(islandMuted)
		ui.Box(c).Grow(1).Height(4).Radius(2).Clip().Background(ui.RGBA(255, 255, 255, .16)).Draw(func(pt *ui.Painter, r ui.Rect) {
			var bar ui.Path
			w := r.W * float32(q)
			bar.MoveTo(r.X, r.Y).LineTo(r.X+w, r.Y).LineTo(r.X+w, r.Y+r.H).LineTo(r.X, r.Y+r.H).Close()
			pt.FillPath(&bar, islandText)
		})
		ui.Text(c, "-"+islandMinutes(m.Duration-at)).FontSize(10.5).FontFeatures("tnum").TextColor(islandMuted)
	})
}

// islandMinutes is a time in the song, "02:44".
func islandMinutes(d time.Duration) string {
	s := int(max(0, d.Seconds()))
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

// mediaControls are ⏮ ⏯ ⏭, through Windows' media controls.
func (p *islandPresenter) mediaControls(c *ui.Context, m islandMedia) {
	if p.islandAction(c, "Sebelumnya", islandIcons["previous"], false) {
		p.media.Command(mediaPrevious)
	}
	icon, label := islandIcons["play"], "Putar"
	if m.Playing {
		icon, label = islandIcons["pause"], "Jeda"
	}
	if p.islandAction(c, label, icon, true) {
		p.media.Command(mediaToggle)
	}
	if p.islandAction(c, "Berikutnya", islandIcons["next"], false) {
		p.media.Command(mediaNext)
	}
}

// islandMic is the karaoke mic (tabler microphone-2), on while the lyrics
// show; it reports a click.
func (p *islandPresenter) islandMic(c *ui.Context, on bool, size float32) bool {
	label := "Lirik"
	if on {
		label = "Matikan lirik"
	}
	b := ui.ButtonBase(c.Key("island-mic")).Label(label).Tooltip(label).Size(size, size).Radius(size / 2).Center().Shrink(0).FocusRing(false)
	bg, fg, ring := islandActionColors(false, b.Hovered(), b.Pressed())
	if on {
		bg, fg = islandCream, ui.RGB(20, 18, 14)
	}
	b.Background(bg)
	if b.FocusVisible() {
		b.Border(2, ring)
	}
	b.Children(func() { ui.Icon(c, islandIcons["mic"]).Size(size*.5, size*.5).TextColor(fg) })
	if b.Clicked() {
		islandChildHit = true
		return true
	}
	return false
}

// islandPlus is the cream "+" of Aksi cepat, at the right end of whatever
// Ace shows (option D): the hover strip and the card's header.
func (p *islandPresenter) islandPlus(c *ui.Context, size float32) bool {
	b := ui.ButtonBase(c.Key("island-plus")).Label("Aksi cepat").Tooltip("Aksi cepat").Size(size, size).Radius(size / 2).Center().Shrink(0).FocusRing(false)
	bg := islandCream
	if b.Pressed() {
		bg = islandMix(islandCream, ui.RGB(0, 0, 0), .18)
	} else if b.Hovered() {
		bg = islandMix(islandCream, ui.RGB(255, 255, 255), .2)
	}
	b.Background(bg)
	if b.FocusVisible() {
		b.Border(2, islandText)
	}
	b.Children(func() { ui.Icon(c, islandIcons["plus"]).Size(size*.55, size*.55).TextColor(ui.RGB(20, 18, 14)) })
	if b.Clicked() {
		islandChildHit = true
		return true
	}
	return false
}

// islandCount is "+N", a cream badge.
func islandCount(c *ui.Context, n int) {
	ui.Box(c).Height(18).Padding(0, 6).Radius(9).Center().Shrink(0).Background(islandCream).Children(func() {
		ui.Text(c, fmtIslandQueue(n)).FontSize(11).FontWeight(600).FontFeatures("tnum").TextColor(ui.RGB(20, 18, 14))
	})
}

// islandCream is Space's sand, the island's one accent (option D): the
// "+", the mic on, the count.
var islandCream = ui.RGB(215, 195, 160)

// islandChildHit is set, on the island's UI thread, when a button in the
// pill took the click of this frame: it is then not a click on the island.
var islandChildHit bool

// islandIcons are the island's own glyphs, beside appui's.
var islandIcons = func() map[string]*ui.SVG {
	paths := map[string]string{
		"music":    `<path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/>`,
		"timer":    `<path d="M10 2h4m-2 12 3-3"/><circle cx="12" cy="14" r="8"/>`,
		"play":     `<path d="M7 4.5v15l12-7.5Z" fill="currentColor"/>`,
		"pause":    `<rect x="6" y="4" width="4" height="16" rx="1" fill="currentColor"/><rect x="14" y="4" width="4" height="16" rx="1" fill="currentColor"/>`,
		"next":     `<path d="M5 5v14l10-7Z" fill="currentColor"/><path d="M19 5v14"/>`,
		"close":    `<path d="M6 6l12 12M18 6 6 18"/>`,
		"previous": `<path d="M19 5v14L9 12Z" fill="currentColor"/><path d="M5 5v14"/>`,
		"left":     `<path d="m15 18-6-6 6-6"/>`,
		"right":    `<path d="m9 18 6-6-6-6"/>`,
		"plus":     `<path d="M12 5v14M5 12h14"/>`,
		"send":     `<path d="m22 2-7 20-4-9-9-4Z"/><path d="M22 2 11 13"/>`,
		"bell":     `<path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9"/><path d="M10.3 21a1.94 1.94 0 0 0 3.4 0"/>`,
		"moon":     `<path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/>`,
		"home":     `<path d="m3 10 9-7 9 7v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z"/><path d="M9 22V12h6v10"/>`,
		"sync":     `<path d="M21 12a9 9 0 0 1-15 6.7L3 16"/><path d="M3 12a9 9 0 0 1 15-6.7L21 8"/><path d="M21 3v5h-5M3 21v-5h5"/>`,
		"upload":   `<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m17 8-5-5-5 5M12 3v12"/>`,
		// tabler:microphone-2, the handheld karaoke mic: two strokes, clear
		// at 14 px (lucide's mic-vocal has a cable that blurs small).
		"mic": `<path d="M15 12.9a5 5 0 1 0 -3.902 -3.9"/><path d="M15 12.9l-3.902 -3.899l-7.513 8.584a2 2 0 1 0 2.827 2.83l8.588 -7.515"/>`,
	}
	icons := make(map[string]*ui.SVG, len(paths))
	for name, path := range paths {
		icons[name] = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + path + `</svg>`))
	}
	return icons
}()

func fmtIslandQueue(n int) string { return "+" + strconv.Itoa(n) }

// islandFrameStep is the time the spring advances in a frame: none on the
// first, and at most 50 ms, so a late frame does not skip the motion.
func islandFrameStep(last, now time.Time) float64 {
	if last.IsZero() {
		return 0
	}
	return math.Max(0, math.Min(now.Sub(last).Seconds(), .05))
}

// islandGlyphColor is the kind's accent of each style, as in the approved
// canvas (dceda2c54836).
func islandGlyphColor(style, kind string) ui.Color {
	switch style {
	case "B":
		switch kind {
		case "deadline", "reminder":
			return ui.RGB(232, 194, 122)
		case "meeting":
			return ui.RGB(168, 194, 172)
		}
		return ui.RGB(227, 160, 127)
	case "C":
		switch kind {
		case "task":
			return ui.RGB(10, 132, 255)
		case "meeting":
			return ui.RGB(52, 199, 89)
		}
		return ui.RGB(255, 159, 10)
	}
	switch kind {
	case "task":
		return ui.RGB(10, 132, 255)
	case "deadline", "reminder", appui.NoticeEmergency:
		return ui.RGB(255, 69, 58)
	case "meeting":
		return ui.RGB(48, 209, 88)
	}
	return ui.RGB(255, 159, 10)
}

// opaque drops a surface's translucency, for text drawn with its color.
func opaque(c ui.Color) ui.Color { return ui.RGB(c.R, c.G, c.B) }
func insideIsland(x, y float64, g [3]float64) bool {
	w, h, r := g[0], g[1], math.Min(g[2], g[1]/2)
	if x < 0 || y < 0 || x >= w || y >= h {
		return false
	}
	dx := math.Max(math.Max(r-x, x-(w-r)), 0)
	dy := math.Max(math.Max(r-y, y-(h-r)), 0)
	return dx*dx+dy*dy <= r*r
}

// islandKindLabel names where a notice comes from: "Rapat" for a
// meeting's, whatever channel carried it.
func islandKindLabel(kind string) string {
	if l, ok := map[string]string{"ping": "Ping", "task": "Tugas", "meeting": "Rapat", "reminder": "Pengingat", "deadline": "Tenggat", "update": "Pembaruan", "note": "Catatan", appui.BirthdayDeliveryConfirm: "Ulang Tahun", appui.BirthdayDeliverySummary: "Ulang Tahun", appui.NoticeAce: "Kenalan", appui.NoticeTest: "Percobaan", appui.NoticeEmergency: "Darurat"}[kind]; ok {
		return l
	}
	return "Pengingat"
}

// dismissAll closes the notice and drops the ones waiting: Tutup semua.
func (p *islandPresenter) dismissAll() {
	account := p.account()
	p.mu.Lock()
	var read []string
	if p.m.Current != nil {
		read = append(read, p.m.Current.Tag)
	}
	for _, it := range p.m.Queue {
		read = append(read, it.Tag)
	}
	p.ensureInbox(time.Now())
	for _, e := range p.inbox.box.of(account) {
		read = append(read, e.Notice.Tag)
	}
	p.m.DismissAll(time.Now())
	if p.inbox.box.clear(account) {
		p.inbox.changed = true
		p.saveInbox()
	}
	p.inbox.open = false
	p.mu.Unlock()
	p.readInApp(read)
	p.redraw()
}

func (p *islandPresenter) dismiss() {
	account := p.account()
	p.mu.Lock()
	// Acted on (Buka, Tunda, Tutup): out of the inbox; in the inbox, the
	// next one kept follows.
	if !p.handled(time.Now(), account) {
		p.m.Dismiss(time.Now())
	}
	p.mu.Unlock()
	p.redraw()
}
func (p *islandPresenter) act(link string) {
	p.d.win.Update(func() {
		if link != "" {
			u, _ := url.Parse(link)
			// An update's actions come from the island only, never from a
			// link opened outside Space.
			if u != nil && u.Scheme == "himasif-space" && u.Host == "update" {
				p.d.updater.handleLink(u)
				return
			}
			if u != nil && u.Scheme == "himasif-space" && u.Host == "ace" {
				p.d.handleAceLink(u)
				return
			}
			if u != nil && u.Scheme == "himasif-space" && u.Host == "darurat" {
				p.d.handleEmergencyLink(u)
				return
			}
			action := ""
			if u != nil {
				action = u.Query().Get("action")
			}
			activate := u == nil || (action != "snooze" && action != "confirm" && action != "later")
			p.d.handleNotificationLink(link, activate)
		} else {
			p.d.win.Show()
			p.d.win.Focus()
		}
	})
}

type deliveryToast struct {
	appui.Notifier
	n    api.Delivery
	link string
}

func (n deliveryToast) Present(appui.Notice) error { return showDeviceNotification(n.n, n.link) }

type deliveryIsland struct {
	p    *islandPresenter
	n    api.Delivery
	link string
}

func (n deliveryIsland) Present(x appui.Notice) error {
	return n.p.offer(x, func() { n.p.reportFallback(showDeviceNotification(n.n, n.link)) })
}

// deliveryNotice is a delivery as the island and Windows show it.
func deliveryNotice(uid id.ID, n api.Delivery) appui.Notice {
	link := notificationLink(uid, n, "open")
	x := appui.Notice{Kind: appui.DeliveryKind(n), Title: n.Title, Body: appui.NoticeDate(n.Body), Tag: uid.String() + ":" + n.ID.String(), Link: link, AccountID: uid.String(), Actions: []appui.NoticeAction{{Label: "Tunda 15 menit", Link: notificationLink(uid, n, "snooze")}}}
	switch n.SourceKind {
	case appui.BirthdayDeliveryConfirm:
		x.OpenLabel = "Sudah diucapkan"
		x.Link = notificationLink(uid, n, "confirm")
		x.Actions = []appui.NoticeAction{{Label: "Nanti", Link: notificationLink(uid, n, "later")}}
	case appui.BirthdayDeliverySummary:
		x.OpenLabel = "Buka Ringkasan"
		x.Actions = nil
	}
	x.Group, x.GroupLabel = appui.DeliveryGroup(n)
	if n.SpaceID != nil {
		x.Space = *n.SpaceID
	}
	return x
}

func (d *desktopDevice) presentDelivery(uid id.ID, n api.Delivery, link string, prefs devicePreferences) error {
	x := deliveryNotice(uid, n)
	if n.SourceKind != appui.BirthdayDeliveryConfirm {
		x.Link = link
	}
	return (appui.MultiNotifier{Base: deliveryToast{d.app.Notifier, n, link}, Extra: []appui.NoticePresenter{deliveryIsland{d.island, n, link}}, ReplaceBase: prefs.IslandReplaceToast}).Present(x)
}
