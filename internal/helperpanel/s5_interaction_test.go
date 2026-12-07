package helperpanel

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
)

func TestS5HoverDelayAndDrag(t *testing.T) {
	start := time.Unix(10, 0)
	var hover s5Hover
	if hover.update(start, true, false, false) ||
		hover.update(start.Add(s5HoverDelay-time.Millisecond), true, false, false) {
		t.Fatal("controls appeared before the hover delay")
	}
	reveal := start.Add(s5HoverDelay)
	if !hover.update(reveal, true, false, false) ||
		!hover.update(reveal.Add(s5HoverGrace-time.Millisecond), false, false, false) {
		t.Fatal("controls disappeared while moving toward the buttons")
	}
	if !hover.update(reveal.Add(time.Second), false, true, false) {
		t.Fatal("a held pin must keep the controls visible during a drag")
	}
	if hover.update(reveal.Add(2*time.Second), false, false, false) ||
		hover.update(reveal.Add(3*time.Second), true, true, true) {
		t.Fatal("controls remained visible after leaving an idle island or entering position mode")
	}
}

func TestS5InputRegionPreservesPassthrough(t *testing.T) {
	card := mygo.Rectangle{X: 24, Width: 164, Height: 34}
	left := mygo.Rectangle{Y: 3, Width: 24, Height: 27}
	right := mygo.Rectangle{X: 188, Y: 3, Width: 24, Height: 27}
	snapshot := s5InteractionSnapshot{Card: card, Buttons: [2]mygo.Rectangle{left, right}}
	if got := snapshot.inputRegion(true, false, false); got != [3]mygo.Rectangle{} {
		t.Fatalf("hidden controls must let all clicks through: %+v", got)
	}
	if got := snapshot.inputRegion(true, false, true); got != [3]mygo.Rectangle{{}, left, right} {
		t.Fatalf("only the revealed controls should receive clicks: %+v", got)
	}
	if got := snapshot.inputRegion(false, false, true); got != [3]mygo.Rectangle{card, left, right} {
		t.Fatalf("turning off passthrough should include the card: %+v", got)
	}
	if got := snapshot.inputRegion(true, true, false); got != [3]mygo.Rectangle{card} {
		t.Fatalf("position editing should receive clicks on the card: %+v", got)
	}
}
