package ui

import "testing"

func TestSuperellipseRadiusCompensation(t *testing.T) {
	s := RoundedSuperellipse(Rect{W: 160, H: 80}, [4]float32{14, 14, 14, 14})
	if s.Extents != [4]float32{21, 21, 21, 21} {
		t.Fatal(s.Extents)
	}
	for _, pt := range [][2]float32{{.1, .1}, {5, 5}, {10, 2}, {40, 20}} {
		if s.Contains(pt[0], pt[1]) != s.Path().Contains(pt[0], pt[1]) {
			t.Fatal("paint/hit outline differs", pt)
		}
	}
	small := RoundedSuperellipse(Rect{W: 100, H: 20}, [4]float32{14, 14, 14, 14})
	if small.Extents[0] > 10 {
		t.Fatal("overlapping corners", small.Extents)
	}
	circle := RoundedSuperellipse(Rect{W: 40, H: 40}, [4]float32{100, 100, 100, 100})
	if !circle.IsCircle() || circle.Contains(1, 1) {
		t.Fatal("circle changed")
	}
}
