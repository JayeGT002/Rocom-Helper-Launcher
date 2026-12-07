package helperpanel

import "github.com/egoist/mygo"

const s5SnapDistance = 12

type reminderSize struct{ width, height int }

var (
	// Two 24-DIP side controls share the window with the card.
	compactReminder       = reminderSize{222, 44}
	editingReminder       = reminderSize{286, 50}
	markedCaptureReminder = reminderSize{286, 44}
	battleReminder        = reminderSize{414, 154}
)

type reminderAnchor struct {
	centerX int
	top     bool
}

func nearestReminderAnchor(bounds, area mygo.Rectangle) reminderAnchor {
	return reminderAnchor{
		centerX: bounds.X + bounds.Width/2,
		top:     bounds.Y-area.Y <= area.Y+area.Height-bounds.Y-bounds.Height,
	}
}

func constrainReminder(bounds, area mygo.Rectangle, snap int) mygo.Rectangle {
	if area.Width <= 0 || area.Height <= 0 {
		return bounds
	}
	bounds.X = snapAxis(bounds.X, area.X, area.Width, bounds.Width, snap)
	bounds.Y = snapAxis(bounds.Y, area.Y, area.Height, bounds.Height, snap)
	return bounds
}

func snapAxis(position, start, available, size, snap int) int {
	end := max(start, start+available-size)
	position = max(start, min(position, end))
	if position-start <= snap && position-start <= end-position {
		return start
	}
	if end-position <= snap {
		return end
	}
	return position
}

func resizeReminder(bounds, area mygo.Rectangle, size reminderSize, anchor reminderAnchor) mygo.Rectangle {
	bounds.X = anchor.centerX - size.width/2
	if !anchor.top {
		bounds.Y += bounds.Height - size.height
	}
	bounds.Width, bounds.Height = size.width, size.height
	return constrainReminder(bounds, area, 0)
}

func reminderWorkArea(bounds mygo.Rectangle) mygo.Rectangle {
	center := mygo.Point{X: bounds.X + bounds.Width/2, Y: bounds.Y + bounds.Height/2}
	return mygo.Screen.DisplayNearestPoint(center).WorkArea
}
