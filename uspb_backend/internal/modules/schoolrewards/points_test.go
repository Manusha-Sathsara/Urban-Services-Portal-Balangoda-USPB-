package schoolrewards

import "testing"

func TestTotalCollectionPoints(t *testing.T) {
	items := []WasteItem{
		{Quantity: 3, PointsPerUnit: 50},
		{Quantity: 2, PointsPerUnit: 40},
	}

	got, err := TotalCollectionPoints(items)
	if err != nil {
		t.Fatal(err)
	}
	if got != 230 {
		t.Errorf("got %d points, want 230", got)
	}
}
