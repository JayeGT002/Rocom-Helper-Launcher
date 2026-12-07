package helperpanel

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestReminderSnapsBelowTopTaskbarAndExpandsDown(t *testing.T) {
	// A display above and left of the primary one, with a top taskbar.
	area := mygo.Rectangle{X: -1920, Y: -1040, Width: 1920, Height: 1040}
	moving := mygo.Rectangle{
		X: -900, Y: area.Y + 7, Width: editingReminder.width, Height: editingReminder.height,
	}
	docked := constrainReminder(moving, area, s5SnapDistance)
	if docked.Y != area.Y || docked.X != moving.X {
		t.Fatalf("snap = %+v, want Y=%d and original X=%d", docked, area.Y, moving.X)
	}

	anchor := nearestReminderAnchor(docked, area)
	if !anchor.top {
		t.Fatal("a top-docked reminder must anchor to the top")
	}
	for _, size := range []reminderSize{compactReminder, markedCaptureReminder, battleReminder, editingReminder} {
		docked = resizeReminder(docked, area, size, anchor)
		if docked.Y != area.Y || docked.Height != size.height || docked.X+docked.Width/2 != anchor.centerX {
			t.Fatalf("size change unpinned the top edge or center: %+v", docked)
		}
	}
}

func TestReminderPreservesBottomEdgeAndLeavesSnapRange(t *testing.T) {
	area := mygo.Rectangle{Width: 1920, Height: 1040}
	moving := mygo.Rectangle{
		X: 1681 - editingReminder.width, Y: area.Height - editingReminder.height - 5,
		Width: editingReminder.width, Height: editingReminder.height,
	}
	docked := constrainReminder(moving, area, s5SnapDistance)
	anchor := nearestReminderAnchor(docked, area)
	battle := resizeReminder(docked, area, battleReminder, anchor)
	if anchor.top || battle.Y+battle.Height != area.Height || battle.X+battle.Width/2 != anchor.centerX {
		t.Fatalf("battle reminder moved off the bottom edge or center: %+v", battle)
	}

	moving.Y = area.Height - moving.Height - s5SnapDistance - 1
	if free := constrainReminder(moving, area, s5SnapDistance); free != moving {
		t.Fatalf("position outside the snap distance changed: %+v", free)
	}
}

func TestReminderRestoresCenterAfterExpansionAtRightEdge(t *testing.T) {
	area := mygo.Rectangle{X: -1920, Width: 1920, Height: 1040}
	compact := mygo.Rectangle{
		X: -compactReminder.width, Y: area.Height - compactReminder.height,
		Width: compactReminder.width, Height: compactReminder.height,
	}
	anchor := nearestReminderAnchor(compact, area)
	battle := resizeReminder(compact, area, battleReminder, anchor)
	if battle.X+battle.Width != area.X+area.Width {
		t.Fatalf("expanded reminder overflows the screen edge: %+v", battle)
	}
	if restored := resizeReminder(battle, area, compactReminder, anchor); restored != compact {
		t.Fatalf("collapsed reminder drifted from its original position: %+v", restored)
	}
}
