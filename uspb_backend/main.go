package main

import (
	"fmt"

	"github.com/BalangodaUC/uspb_backend/internal/modules/schoolrewards"
)

func main() {
	items := []schoolrewards.WasteItem{
		{Quantity: 3, PointsPerUnit: 50},
		{Quantity: 2, PointsPerUnit: 40},
	}

	points, err := schoolrewards.TotalCollectionPoints(items)
	if err != nil {
		fmt.Println("Could not calculate points: ", err)
		return
	}

	fmt.Println("Points earned: ", points)
}
