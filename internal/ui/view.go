package ui

import (
	"fmt"
	"image/color"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget/material"
)

const sidebarWidth = 290

// layoutRoot draws the whole screen: header on top, body below.
func (s *UIState) layoutRoot(gtx layout.Context, th *material.Theme) layout.Dimensions {
	metrics := s.snapshotMetrics()
	s.syncRowClicks(gtx, metrics)
	rows, sum := buildRows(metrics)

	return layout.UniformInset(14).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.layoutHeader(gtx, th)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return s.layoutBody(gtx, th, rows, sum)
			}),
		)
	})
}

func (s *UIState) layoutHeader(gtx layout.Context, th *material.Theme) layout.Dimensions {
	return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.H6(th, "TOKEN BUCKET RATE LIMITER")
				lbl.Color = colPrimary
				lbl.Font.Weight = font.Bold
				return lbl.Layout(gtx)
			}),
			flexSpacer(),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				msg, col := s.getStatus()
				lbl := material.Body2(th, msg)
				lbl.Color = col
				lbl.Font.Weight = font.Bold
				return lbl.Layout(gtx)
			}),
		)
	})
}

func (s *UIState) layoutBody(gtx layout.Context, th *material.Theme, rows []BucketRow, sum tableSummary) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.layoutSidebar(gtx, th)
		}),
		layout.Rigid(layout.Spacer{Width: 12}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return s.layoutMainPanel(gtx, th, rows, sum)
		}),
	)
}

// --- left column: controls ----------------------------------------------

func (s *UIState) layoutSidebar(gtx layout.Context, th *material.Theme) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Dp(sidebarWidth)
	gtx.Constraints.Max.X = gtx.Constraints.Min.X

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(s.configCard(th)),
		layout.Rigid(layout.Spacer{Height: 10}.Layout),
		layout.Rigid(s.simulatorCard(th)),
		layout.Rigid(layout.Spacer{Height: 10}.Layout),
		layout.Rigid(s.persistenceCard(th)),
	)
}

func (s *UIState) configCard(th *material.Theme) layout.Widget {
	return card(
		layout.Rigid(sectionTitle(th, "Bucket Configuration")),
		layout.Rigid(layout.Spacer{Height: 8}.Layout),
		layout.Rigid(caption(th, "Client / Key ID")),
		layout.Rigid(styledInput(th, &s.keyEditor, "e.g. user_101")),
		layout.Rigid(layout.Spacer{Height: 6}.Layout),
		layout.Rigid(caption(th, "Max Capacity (Tokens)")),
		layout.Rigid(styledInput(th, &s.capEditor, "10")),
		layout.Rigid(layout.Spacer{Height: 6}.Layout),
		layout.Rigid(caption(th, "Refill Rate (Tokens/sec)")),
		layout.Rigid(styledInput(th, &s.rateEditor, "2")),
		layout.Rigid(layout.Spacer{Height: 10}.Layout),
		layout.Rigid(styledBtn(th, &s.createBtn, "Create / Update Bucket", colPrimary).Layout),
	)
}

func (s *UIState) simulatorCard(th *material.Theme) layout.Widget {
	return card(
		layout.Rigid(sectionTitle(th, "Traffic Simulator")),
		layout.Rigid(layout.Spacer{Height: 6}.Layout),
		layout.Rigid(caption(th, "Request Token Cost")),
		layout.Rigid(styledInput(th, &s.costEditor, "1")),
		layout.Rigid(layout.Spacer{Height: 8}.Layout),
		btnRow(
			styledBtn(th, &s.sendOneBtn, "Send 1 Req", colSuccess).Layout,
			styledBtn(th, &s.burstBtn, "Burst (5x)", colNeutral).Layout,
		),
		layout.Rigid(layout.Spacer{Height: 6}.Layout),
		layout.Rigid(styledBtn(th, &s.stressBtn, "32-Goroutine Stress Test", colWarning).Layout),
	)
}

func (s *UIState) persistenceCard(th *material.Theme) layout.Widget {
	return card(
		layout.Rigid(sectionTitle(th, "Bucket & Persistence")),
		layout.Rigid(layout.Spacer{Height: 8}.Layout),
		btnRow(
			styledBtn(th, &s.refillBtn, "Refill Full", colNeutral).Layout,
			styledBtn(th, &s.deleteBtn, "Delete Key", colDanger).Layout,
		),
		layout.Rigid(layout.Spacer{Height: 6}.Layout),
		btnRow(
			styledBtn(th, &s.saveBtn, "Save JSON", colPrimary).Layout,
			styledBtn(th, &s.loadBtn, "Load JSON", colNeutral).Layout,
		),
	)
}

// --- right column: metrics + event log ----------------------------------

func (s *UIState) layoutMainPanel(gtx layout.Context, th *material.Theme, rows []BucketRow, sum tableSummary) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(0.58, s.metricsCard(th, rows, sum)),
		layout.Rigid(layout.Spacer{Height: 10}.Layout),
		layout.Flexed(0.42, s.logCard(th)),
	)
}

func (s *UIState) metricsCard(th *material.Theme, rows []BucketRow, sum tableSummary) layout.Widget {
	summary := fmt.Sprintf("Buckets: %d | Total: %d | Allowed: %d | Rejected: %d",
		sum.Buckets, sum.Total, sum.Allowed, sum.Rejected)

	return card(
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(sectionTitle(th, "Live Rate Limiter Metrics")),
				flexSpacer(),
				layout.Rigid(caption(th, summary)),
			)
		}),
		layout.Rigid(layout.Spacer{Height: 8}.Layout),
		layout.Rigid(renderTableRow(th, colPrimary, true, tableHeaders...)),
		layout.Rigid(layout.Spacer{Height: 4}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return material.List(th, &s.tableList).Layout(gtx, len(rows), func(gtx layout.Context, idx int) layout.Dimensions {
				r := rows[idx]
				return s.rowClicks[idx].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx,
						renderTableRow(th, colTextMain, false, r.cells()...))
				})
			})
		}),
	)
}

func (s *UIState) logCard(th *material.Theme) layout.Widget {
	return card(
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(sectionTitle(th, "Real-Time Event Stream")),
				flexSpacer(),
				layout.Rigid(styledBtn(th, &s.clearLogBtn, "Clear Log", colNeutral).Layout),
			)
		}),
		layout.Rigid(layout.Spacer{Height: 6}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			logs := s.snapshotLogs()
			return material.List(th, &s.logList).Layout(gtx, len(logs), func(gtx layout.Context, idx int) layout.Dimensions {
				line := logs[idx]
				lbl := material.Caption(th, line)
				lbl.Color = logColor(line)
				return lbl.Layout(gtx)
			})
		}),
	)
}

// logColor picks the color of a log line from its event tag.
func logColor(line string) color.NRGBA {
	switch {
	case strings.Contains(line, "ALLOWED"), strings.Contains(line, "COMPLETE"), strings.Contains(line, "PERSIST"):
		return colSuccess
	case strings.Contains(line, "REJECTED"), strings.Contains(line, "DELETED"):
		return colWarning
	case strings.Contains(line, "ERROR"):
		return colDanger
	default:
		return colTextSub
	}
}
