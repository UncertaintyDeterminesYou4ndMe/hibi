package main

import (
	_ "embed"

	"github.com/egoist/mygo/ui"
)

// The hamster drawn in orange marker: drinking water, caring for its eyes,
// stretching and focusing. Cut out of a photo of the drawings, 240 pixels
// on the long side, which is 80pt at 3x.
var (
	//go:embed icon/hamster-drink.png
	hamsterDrinkPNG []byte
	//go:embed icon/hamster-eyes.png
	hamsterEyesPNG []byte
	//go:embed icon/hamster-stretch.png
	hamsterStretchPNG []byte
	//go:embed icon/hamster-focus.png
	hamsterFocusPNG []byte

	hamsterDrink   = mustBitmap(hamsterDrinkPNG)
	hamsterEyes    = mustBitmap(hamsterEyesPNG)
	hamsterStretch = mustBitmap(hamsterStretchPNG)
	hamsterFocus   = mustBitmap(hamsterFocusPNG)
)

func mustBitmap(data []byte) *ui.Bitmap {
	b, err := ui.DecodeBitmap(data)
	if err != nil {
		panic(err)
	}
	return b
}
