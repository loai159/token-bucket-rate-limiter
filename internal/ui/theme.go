package ui

import (
	"image/color"

	"gioui.org/widget/material"
)

// Color palette of the control panel.
var (
	colBg       = color.NRGBA{R: 15, G: 23, B: 42, A: 255}
	colCard     = color.NRGBA{R: 30, G: 41, B: 59, A: 255}
	colInputBg  = color.NRGBA{R: 15, G: 23, B: 42, A: 255}
	colPrimary  = color.NRGBA{R: 14, G: 165, B: 233, A: 255}
	colSuccess  = color.NRGBA{R: 34, G: 197, B: 94, A: 255}
	colWarning  = color.NRGBA{R: 245, G: 158, B: 11, A: 255}
	colDanger   = color.NRGBA{R: 239, G: 68, B: 68, A: 255}
	colNeutral  = color.NRGBA{R: 71, G: 85, B: 105, A: 255}
	colTextMain = color.NRGBA{R: 248, G: 250, B: 252, A: 255}
	colTextSub  = color.NRGBA{R: 148, G: 163, B: 184, A: 255}
)

func newTheme() *material.Theme {
	th := material.NewTheme()
	th.Fg = colTextMain
	th.Bg = colCard
	return th
}
