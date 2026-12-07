package helperpanel

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"time"

	"github.com/egoist/mygo"
)

//go:embed s5-feed.js
var s5FeedScript string

//go:embed s5-overlay.html
var s5OverlayHTML string

type s5Battle struct {
	ID            int       `json:"id"`
	Name          string    `json:"name"`
	Shiny         *bool     `json:"shiny"`
	Level         *int      `json:"level"`
	Gender        string    `json:"gender"`
	Weight        *float64  `json:"weight"`
	Height        *float64  `json:"height"`
	Voice         *float64  `json:"voice"`
	WeightPercent *float64  `json:"weight_percent"`
	HeightPercent *float64  `json:"height_percent"`
	VoicePercent  *float64  `json:"voice_percent"`
	WeightMedal   *int      `json:"weight_medal"`
	VoiceMedal    *int      `json:"voice_medal"`
	Nature        *s5Nature `json:"nature"`
	Types         []int     `json:"types"`
	BloodID       *int      `json:"blood_id"`
	Traits        []string  `json:"traits"`
	Avatar        string    `json:"avatar"`
}

type s5Nature struct {
	Name     string `json:"name"`
	Positive string `json:"positive"`
	Negative string `json:"negative"`
}

type s5Update struct {
	Status           string    `json:"status"`
	Count            *int      `json:"count"`
	Battle           *s5Battle `json:"battle"`
	CaughtAvatar     string    `json:"caught_avatar"`
	CaughtBloodID    *int      `json:"caught_blood_id,omitempty"`
	CaughtTraits     []string  `json:"caught_traits,omitempty"`
	ResetUnconfirmed bool      `json:"reset_unconfirmed,omitempty"`
}

// s5Reminder belongs to one Helper panel. The mutable window state is only
// accessed on the UI thread.
type s5Reminder struct {
	panel       *mygo.Window
	overlay     *mygo.Window
	editing     bool
	pinDragging bool
	positionRev uint64
	anchor      reminderAnchor
	cancel      context.CancelFunc
}

func newS5Reminder(panel *mygo.Window) *s5Reminder {
	ctx, cancel := context.WithCancel(context.Background())
	r := &s5Reminder{panel: panel, cancel: cancel}
	r.show()
	go r.watch(ctx)
	return r
}

func (r *s5Reminder) defaultBounds() mygo.Rectangle {
	area := mygo.Screen.DisplayMatching(r.panel.Bounds()).WorkArea
	return mygo.Rectangle{
		X:      area.X + max(0, area.Width-compactReminder.width-14),
		Y:      area.Y + max(0, area.Height-compactReminder.height-12),
		Width:  compactReminder.width,
		Height: compactReminder.height,
	}
}

func (r *s5Reminder) show() {
	if r.overlay != nil {
		return
	}
	registerS5Overlay()
	bounds := r.defaultBounds()
	window := mygo.NewWindow(mygo.WindowOptions{
		Title:             "S5 盒子提醒",
		URL:               s5OverlayScheme + "://localhost/",
		X:                 bounds.X,
		Y:                 bounds.Y,
		Width:             bounds.Width,
		Height:            bounds.Height,
		StateKey:          "s5-reminder",
		Frameless:         true,
		Transparent:       true,
		AlwaysOnTop:       true,
		SkipTaskbar:       true,
		IgnoreMouseEvents: true,
		DisableResize:     true,
		DisableMaximize:   true,
		DisableFullScreen: true,
		DisableShadow:     true,
		Hidden:            true,
		Page:              mygo.PageOptions{Untrusted: true},
	})
	r.overlay = window
	bounds = window.Bounds()
	r.anchor = nearestReminderAnchor(bounds, reminderWorkArea(bounds))
	ctx, stopInteraction := context.WithCancel(context.Background())
	window.OnReadyToShow(func() {
		window.SetInputRegion([]mygo.Rectangle{})
		window.SetIgnoreMouseEvents(false)
		window.ShowInactive()
		go r.trackInteraction(ctx, window)
	})
	window.OnClosed(func() {
		stopInteraction()
		if r.overlay == window {
			r.overlay = nil
			r.editing = false
			r.pinDragging = false
		}
	})
}

func (r *s5Reminder) hide() {
	if window := r.overlay; window != nil {
		r.setEditing(false)
		r.overlay = nil
		r.pinDragging = false
		window.Close()
	}
}

func (r *s5Reminder) close() {
	r.cancel()
	r.hide()
}

func (r *s5Reminder) setEditing(editing bool) {
	if r.overlay == nil || r.editing == editing {
		return
	}
	r.editing = editing
	if editing {
		r.pinDragging = false
		r.resize(editingReminder)
		return
	}
	bounds := r.overlay.Bounds()
	area := reminderWorkArea(bounds)
	next := constrainReminder(bounds, area, s5SnapDistance)
	r.anchor = nearestReminderAnchor(next, area)
	if next != bounds {
		r.overlay.SetPosition(next.X, next.Y)
	}
}

func (r *s5Reminder) resize(size reminderSize) (bounds, area mygo.Rectangle) {
	bounds = r.overlay.Bounds()
	area = reminderWorkArea(bounds)
	next := resizeReminder(bounds, area, size, r.anchor)
	if next != bounds {
		r.overlay.SetBounds(next)
	}
	return next, area
}

type panelSnapshot struct {
	Actions []string `json:"actions"`
	Feed    string   `json:"feed"`
}

// Give the CSS width and height transitions time to finish before clipping
// the shrinking card to the smaller native viewport.
const s5CollapseDelay = 200 * time.Millisecond

func (r *s5Reminder) watch(ctx context.Context) {
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	panel := r.panel.Page()
	var lastWindow *mygo.Window
	var lastFeed string
	var lastEditing bool
	var lastPositionRev uint64
	var lastSize reminderSize
	var collapseUntil time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		var visible, editing bool
		mygo.RunOnMain(func() {
			visible, editing = r.overlay != nil, r.editing
		})
		value, err := eval(ctx, panel, fmt.Sprintf(`return JSON.stringify({
			actions: window.rocomPanelEnhancements?.read(%t, %t) ?? [],
			feed: window.rocomLauncherS5?.() ?? "",
		})`, visible, editing))
		raw, _ := value.(string)
		var snapshot panelSnapshot
		if err != nil || len(raw) > 8192 || json.Unmarshal([]byte(raw), &snapshot) != nil {
			continue
		}

		var overlay *mygo.Window
		var pinDragging bool
		var positionRev uint64
		mygo.RunOnMain(func() {
			if ctx.Err() != nil {
				return
			}
			if len(snapshot.Actions) <= 8 {
				for _, action := range snapshot.Actions {
					switch action {
					case "s5-visibility":
						if r.overlay == nil {
							r.show()
						} else {
							r.hide()
						}
					case "s5-position":
						r.setEditing(!r.editing)
					case "s5-reset-position":
						if r.overlay != nil {
							r.setEditing(false)
							bounds := r.defaultBounds()
							r.anchor = nearestReminderAnchor(bounds, reminderWorkArea(bounds))
							r.overlay.SetBounds(bounds)
							lastWindow = nil
						}
					}
				}
			}
			overlay, editing = r.overlay, r.editing
			pinDragging = r.pinDragging
			positionRev = r.positionRev
		})
		if overlay == nil || pinDragging ||
			(!editing && collapseUntil.IsZero() && overlay == lastWindow && snapshot.Feed == lastFeed &&
				editing == lastEditing && positionRev == lastPositionRev) {
			continue
		}

		update := s5Update{Status: "connecting"}
		if snapshot.Feed != "" && json.Unmarshal([]byte(snapshot.Feed), &update) != nil {
			continue
		}
		payload, err := json.Marshal(update)
		if err != nil {
			continue
		}
		size := compactReminder
		if editing {
			size = editingReminder
		} else if update.Battle != nil {
			size = battleReminder
		} else if update.Status == "caught" && len(update.CaughtTraits) > 0 {
			size = markedCaptureReminder
		}
		var alignTop, dockedTop, render, collapsing bool
		mygo.RunOnMain(func() {
			if r.overlay != overlay || r.pinDragging {
				return
			}
			render = true
			bounds := overlay.Bounds()
			var area mygo.Rectangle
			collapsing = !editing && lastWindow == overlay &&
				size.width <= bounds.Width && size.height <= bounds.Height &&
				(size.width < bounds.Width || size.height < bounds.Height) &&
				(size != lastSize || time.Now().Before(collapseUntil))
			if collapsing {
				area = reminderWorkArea(bounds)
			} else {
				bounds, area = r.resize(size)
			}
			alignTop = r.anchor.top
			dockedTop = area.Height > 0 && bounds.Y == area.Y
		})
		if !render {
			continue
		}
		result, err := eval(ctx, overlay.Page(), fmt.Sprintf(
			"return window.renderS5?.(%s,%t,%t,%t)", payload, editing, alignTop, dockedTop,
		))
		if err == nil && (result == "shown" || result == "finish") {
			if !collapsing {
				collapseUntil = time.Time{}
			} else if size != lastSize || collapseUntil.IsZero() {
				collapseUntil = time.Now().Add(s5CollapseDelay)
			}
			lastSize = size
			lastWindow, lastFeed, lastEditing, lastPositionRev = overlay, snapshot.Feed, editing, positionRev
			if result == "finish" {
				mygo.RunOnMain(func() {
					if r.overlay == overlay {
						r.setEditing(false)
					}
				})
			}
		}
	}
}

func eval(ctx context.Context, page *mygo.Page, script string) (any, error) {
	call, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	return page.EvalContext(call, script)
}
