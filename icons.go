package main

import (
	"embed"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"sync"

	"github.com/egoist/mygo/ui"
)

// Kubai Icons (MIT, assets/icons), drawn by MyGo in their own colours, or
// moved to another hue: the icons are shades of one blue, which a tint
// moves to another hue keeping their saturation and lightness, so that
// they keep their depth.
//
//go:embed assets/icons/*.svg
var iconFiles embed.FS

type iconKey struct {
	name string
	hue  float64
}

var (
	iconsMu sync.Mutex
	icons   = map[iconKey]*ui.SVG{}
	hexRE   = regexp.MustCompile(`#([0-9A-Fa-f]{6})\b`)
)

// icon returns the icon of that file name in a hue (degrees; negative for
// as drawn), parsed once.
func icon(name string, hue float64) *ui.SVG {
	iconsMu.Lock()
	defer iconsMu.Unlock()
	k := iconKey{name, hue}
	if s, ok := icons[k]; ok {
		return s
	}
	data, err := iconFiles.ReadFile("assets/icons/" + name + ".svg")
	if err != nil {
		panic("icons: no " + name)
	}
	if hue >= 0 {
		data = recolor(data, hue)
	}
	s := ui.MustParseSVG(data)
	icons[k] = s
	return s
}

// tinted shows an icon in another hue.
func tinted(c *ui.Context, name string, hue float64, size float32) ui.Element {
	return ui.Image(c, icon(name, hue)).Size(size, size)
}

// recolor moves every coloured shade of an SVG to hue; white, black and
// greys stay.
func recolor(svg []byte, hue float64) []byte {
	return hexRE.ReplaceAllFunc(svg, func(m []byte) []byte {
		v, _ := strconv.ParseUint(string(m[1:]), 16, 32)
		r, g, b := float64(v>>16)/255, float64(v>>8&0xff)/255, float64(v&0xff)/255
		_, s, l := toHSL(r, g, b)
		if s < 0.08 {
			return m
		}
		r, g, b = fromHSL(hue/360, s, l)
		return []byte(fmt.Sprintf("#%02X%02X%02X", int(math.Round(r*255)), int(math.Round(g*255)), int(math.Round(b*255))))
	})
}

func toHSL(r, g, b float64) (h, s, l float64) {
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	l = (mx + mn) / 2
	if mx == mn {
		return 0, 0, l
	}
	d := mx - mn
	if l > 0.5 {
		s = d / (2 - mx - mn)
	} else {
		s = d / (mx + mn)
	}
	switch mx {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h / 6, s, l
}

func fromHSL(h, s, l float64) (r, g, b float64) {
	if s == 0 {
		return l, l, l
	}
	q := l + s - l*s
	if l < 0.5 {
		q = l * (1 + s)
	}
	p := 2*l - q
	channel := func(t float64) float64 {
		if t < 0 {
			t++
		}
		if t > 1 {
			t--
		}
		switch {
		case t < 1.0/6:
			return p + (q-p)*6*t
		case t < 0.5:
			return q
		case t < 2.0/3:
			return p + (q-p)*(2.0/3-t)*6
		}
		return p
	}
	return channel(h + 1.0/3), channel(h), channel(h - 1.0/3)
}
