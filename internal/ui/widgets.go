package ui

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

func fillBg(gtx layout.Context, col color.NRGBA, radius unit.Dp) {
	rr := gtx.Dp(radius)
	rect := clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Min}, rr)
	paint.FillShape(gtx.Ops, col, rect.Op(gtx.Ops))
}

func drawCard(gtx layout.Context, w layout.Widget) layout.Dimensions {
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			fillBg(gtx, colCard, 8)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(12).Layout(gtx, w)
		}),
	)
}

// card lays the children out vertically inside a rounded card.
func card(children ...layout.FlexChild) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return drawCard(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	}
}

func styledBtn(th *material.Theme, clk *widget.Clickable, label string, bg color.NRGBA) material.ButtonStyle {
	btn := material.Button(th, clk, label)
	btn.Background = bg
	btn.Color = colTextMain
	btn.CornerRadius = 6
	btn.TextSize = 13
	btn.Inset = layout.Inset{Top: 8, Bottom: 8, Left: 10, Right: 10}
	return btn
}

func styledInput(th *material.Theme, ed *widget.Editor, hint string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Stack{}.Layout(gtx,
			layout.Expanded(func(gtx layout.Context) layout.Dimensions {
				fillBg(gtx, colInputBg, 5)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			}),
			layout.Stacked(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 7, Bottom: 7, Left: 9, Right: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					e := material.Editor(th, ed, hint)
					e.Color = colTextMain
					e.HintColor = colTextSub
					e.TextSize = 13
					return e.Layout(gtx)
				})
			}),
		)
	}
}

// sectionTitle is the bold heading of a card.
func sectionTitle(th *material.Theme, text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := material.Body1(th, text)
		l.Font.Weight = font.Bold
		return l.Layout(gtx)
	}
}

// caption is a small muted label (field names, summaries).
func caption(th *material.Theme, text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := material.Caption(th, text)
		l.Color = colTextSub
		return l.Layout(gtx)
	}
}

// flexSpacer pushes the following Flex children to the far end.
func flexSpacer() layout.FlexChild {
	return layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Point{X: gtx.Constraints.Max.X}}
	})
}

// btnRow places two widgets side by side with equal width.
func btnRow(left, right layout.Widget) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Flexed(1, left),
			layout.Rigid(layout.Spacer{Width: 6}.Layout),
			layout.Flexed(1, right),
		)
	})
}

func renderTableRow(th *material.Theme, col color.NRGBA, bold bool, cols ...string) layout.Widget {
	weights := []float32{2.0, 1.1, 1.1, 1.1, 0.9, 1.0, 1.0, 1.0}
	return func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, len(cols))
		for i, c := range cols {
			textVal := c
			w := weights[i]
			children[i] = layout.Flexed(w, func(gtx layout.Context) layout.Dimensions {
				lbl := material.Body2(th, textVal)
				lbl.Color = col
				if bold {
					lbl.Font.Weight = font.Bold
				}
				return lbl.Layout(gtx)
			})
		}
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
	}
}
