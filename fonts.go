package main

import (
	_ "embed"
	"log"

	"github.com/egoist/mygo/ui"
)

// pixel is the bitmap face of the large time figure on the 统计 page:
// Pixelify Sans Bold (SIL OFL 1.1, assets/fonts/PixelifySans-OFL.txt),
// cut from the variable font at weight 700.
const pixel = "Pixelify Sans"

//go:embed assets/fonts/PixelifySans-Bold.ttf
var pixelFont []byte

func init() {
	if err := ui.RegisterFont(pixelFont, pixel); err != nil {
		log.Printf("registering %s: %v", pixel, err)
	}
}
