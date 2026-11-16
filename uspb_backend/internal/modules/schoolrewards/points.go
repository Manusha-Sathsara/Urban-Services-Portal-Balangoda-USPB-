package schoolrewards

import (
	"fmt"
)

type WasteItem struct {
	Quantity      int
	PointsPerUnit int
}

func TotalCollectionPoints(items []WasteItem) (int, error) {
	total := 0

	for index, item := range items {
		if item.Quantity <= 0 {
			return 0, fmt.Errorf("item %d: quantity must be greater than 0", index+1)
		}
		if item.PointsPerUnit <= 0 {
			return 0, fmt.Errorf("item %d: point rate must be greater than 0", index+1)

		}
		total += item.Quantity * item.PointsPerUnit
	}
	return total, nil
}
