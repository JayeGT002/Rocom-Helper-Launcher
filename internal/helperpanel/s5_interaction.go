package helperpanel

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/egoist/mygo"
)

const (
	s5HoverDelay = 600 * time.Millisecond
	s5HoverGrace = 160 * time.Millisecond
)

type s5Hover struct {
	entered    time.Time
	shownUntil time.Time
	visible    bool
}

func (h *s5Hover) update(now time.Time, over, holding, editing bool) bool {
	if editing {
		*h = s5Hover{}
		return false
	}
	if over || holding {
		if h.entered.IsZero() {
			h.entered = now
		}
		h.visible = h.visible || holding || now.Sub(h.entered) >= s5HoverDelay
		if h.visible {
			h.shownUntil = now.Add(s5HoverGrace)
		}
	} else {
		h.entered = time.Time{}
		h.visible = now.Before(h.shownUntil)
	}
	return h.visible
}

type s5DragSample struct {
	Sequence int
	X, Y     int
	Pin      bool
	Active   bool
}

type s5InteractionSnapshot struct {
	Card    mygo.Rectangle
	Buttons [2]mygo.Rectangle
	PinHeld bool
	Drag    *s5DragSample
	Toggle  bool
	Close   bool
}

func containsReminderPoint(rect mygo.Rectangle, point mygo.Point) bool {
	return point.X >= rect.X && point.X < rect.X+rect.Width &&
		point.Y >= rect.Y && point.Y < rect.Y+rect.Height
}

func (s s5InteractionSnapshot) inputRegion(passthrough, editing, controls bool) [3]mygo.Rectangle {
	var region [3]mygo.Rectangle
	if !passthrough || editing {
		region[0] = s.Card
	}
	if controls && !editing {
		copy(region[1:], s.Buttons[:])
	}
	return region
}

func (r *s5Reminder) trackInteraction(ctx context.Context, overlay *mygo.Window) {
	ticker := time.NewTicker(40 * time.Millisecond)
	defer ticker.Stop()
	page := overlay.Page()
	var hover s5Hover
	var snapshot s5InteractionSnapshot
	var lastRegion [3]mygo.Rectangle
	var lastDrag s5DragSample
	var dragOrigin mygo.Rectangle
	passthrough := true

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		var present, editing bool
		var point mygo.Point
		var size mygo.Rectangle
		mygo.RunOnMain(func() {
			present = r.overlay == overlay
			if present {
				editing = r.editing
				content := overlay.ContentBounds()
				cursor := mygo.Screen.CursorScreenPoint()
				point = mygo.Point{X: cursor.X - content.X, Y: cursor.Y - content.Y}
				size = mygo.Rectangle{Width: content.Width, Height: content.Height}
			}
		})
		if !present {
			return
		}
		if passthrough && !editing && !hover.visible && !containsReminderPoint(size, point) {
			hover = s5Hover{}
			continue
		}

		over := containsReminderPoint(snapshot.Card, point) ||
			hover.visible && (containsReminderPoint(snapshot.Buttons[0], point) || containsReminderPoint(snapshot.Buttons[1], point))
		controls := hover.update(time.Now(), over, snapshot.PinHeld, editing)
		value, err := eval(ctx, page, fmt.Sprintf("return window.readS5Interaction?.(%t,%t) ?? ''", controls, passthrough))
		raw, _ := value.(string)
		var next s5InteractionSnapshot
		if err != nil || raw == "" || json.Unmarshal([]byte(raw), &next) != nil {
			// Keep polling while a document or resize transient settles.
			hover.visible = lastRegion[1].Width > 0 || lastRegion[2].Width > 0
			continue
		}
		snapshot = next
		if snapshot.Toggle && !editing {
			passthrough = !passthrough
		}
		region := snapshot.inputRegion(passthrough, editing, controls)
		mygo.RunOnMain(func() {
			if ctx.Err() != nil || r.overlay != overlay {
				return
			}
			if snapshot.Close && !r.editing {
				r.hide()
				return
			}
			if region != lastRegion {
				overlay.SetInputRegion(region[:])
				lastRegion = region
			}

			drag := snapshot.Drag
			r.pinDragging = drag != nil && drag.Pin && drag.Active && !r.editing
			if drag == nil || drag.Sequence <= 0 || *drag == lastDrag || drag.Pin == r.editing {
				return
			}
			if drag.Pin && !drag.Active {
				r.positionRev++
			}
			if drag.Sequence != lastDrag.Sequence {
				dragOrigin = overlay.Bounds()
			}
			lastDrag = *drag
			target := dragOrigin
			target.X += drag.X
			target.Y += drag.Y
			area := reminderWorkArea(target)
			target = constrainReminder(target, area, s5SnapDistance)
			r.anchor = nearestReminderAnchor(target, area)
			overlay.SetPosition(target.X, target.Y)
		})
	}
}
