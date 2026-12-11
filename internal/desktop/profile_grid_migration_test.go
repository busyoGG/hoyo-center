package desktop

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestCharacterGridTracksAvailableWidth(t *testing.T) {
	var cards [4]ui.Element
	var viewport float32
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20)).Children(func() {
			characterGrid(&viewport).Children(func() {
				for i := range cards {
					cards[i] = ui.Box().Style(style.Height(30))
				}
			})
		})
	}, 800, 200)
	for _, width := range []int{800, 420, 1000} {
		tt.Resize(float32(width), 200)
		tt.Frame()
		tt.Frame()
		columns := characterGridColumns(float32(width - 40))
		if columns > 1 && cards[1].LayoutBounds().Y != cards[0].LayoutBounds().Y {
			t.Fatalf("width %d: second card did not share first row", width)
		}
		if columns < len(cards) && cards[columns].LayoutBounds().Y <= cards[0].LayoutBounds().Y {
			t.Fatalf("width %.0f: card %d did not wrap", float32(width), columns)
		}
	}
}
