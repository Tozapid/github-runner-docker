package ui

import (
	"strconv"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tozapid/github-runner-docker/internal/i18n"
	"github.com/tozapid/github-runner-docker/internal/stats"
)

const statsDays = 30

type statsTab struct {
	root  fyne.CanvasObject
	store *stats.Store

	jobs, failed, wait, minutes *tile
	chart                       *barChart
	most, from                  *widget.Label
}

func newStatsTab(store *stats.Store) *statsTab {
	t := &statsTab{store: store, chart: newBarChart(), most: caption(""), from: caption("")}
	t.jobs, t.failed = newTile(statusOK, i18n.T("Jobs finished")), newTile(statusFail, i18n.T("Jobs failed"))
	t.wait, t.minutes = newTile(statusWait, i18n.T("Average wait in the queue")), newTile(statusRun, i18n.T("Minutes of jobs"))
	tiles := container.New(columns{10}, t.jobs.root, t.failed.root, t.wait.root, t.minutes.root)
	note := caption(i18n.T("Only jobs of the runners of this application are counted. Minutes are rounded up for each job, as GitHub does for its own runners."))
	note.Wrapping = fyne.TextWrapWord
	t.root = container.NewBorder(
		container.NewVBox(bold(i18n.F("Last %d days", statsDays)), tiles, container.New(layout.NewCustomPaddedLayout(6, 0, 0, 0), bold(i18n.T("Jobs per day")))),
		note, nil, nil,
		card(container.NewBorder(t.most, container.NewBorder(nil, nil, t.from, caption(i18n.T("Today"))), nil, nil, t.chart)))
	t.refresh()
	return t
}

func (t *statsTab) refresh() {
	if t.store == nil {
		return
	}
	now := time.Now()
	days, sum := t.store.Last(statsDays, now)
	t.jobs.value.SetText(strconv.Itoa(sum.Jobs))
	t.failed.value.SetText(strconv.Itoa(sum.Failed))
	t.wait.value.SetText(sum.AverageWait().String())
	t.minutes.value.SetText(strconv.Itoa(sum.Minutes))
	most := 0
	for _, d := range days {
		most = max(most, d.Jobs)
	}
	t.most.SetText(i18n.F("Most in a day: %d", most))
	t.from.SetText(now.AddDate(0, 0, 1-statsDays).Format("02.01"))
	t.chart.days, t.chart.most = days, most
	t.chart.Refresh()
}

// barChart shows finished jobs of each day, the failed ones in red.
type barChart struct {
	widget.BaseWidget
	days []stats.Day
	most int
}

func newBarChart() *barChart {
	c := &barChart{days: make([]stats.Day, statsDays)}
	c.ExtendBaseWidget(c)
	return c
}

func (c *barChart) CreateRenderer() fyne.WidgetRenderer {
	const pad = 8
	var good, bad []*canvas.Rectangle
	r := &paintRenderer{min: fyne.NewSize(200, 80)}
	base := canvas.NewRectangle(nil)
	r.objects = append(r.objects, base)
	for range statsDays {
		g, b := canvas.NewRectangle(nil), canvas.NewRectangle(nil)
		g.CornerRadius, b.CornerRadius = 2, 2
		good, bad = append(good, g), append(bad, b)
		r.objects = append(r.objects, g, b)
	}
	r.layout = func(s fyne.Size) {
		step := (s.Width - 2*pad) / statsDays
		w, h := step*0.7, s.Height-1
		place := func(o fyne.CanvasObject, i, n, below int) {
			unit := h / float32(max(c.most, 1))
			o.Resize(fyne.NewSize(w, unit*float32(n)))
			o.Move(fyne.NewPos(pad+step*float32(i)+(step-w)/2, h-unit*float32(n+below)))
		}
		for i, d := range c.days {
			place(bad[i], i, d.Failed, 0)
			place(good[i], i, d.Jobs-d.Failed, d.Failed)
		}
		base.Resize(fyne.NewSize(s.Width-2*pad, 1))
		base.Move(fyne.NewPos(pad, h))
	}
	r.paint = func() {
		base.FillColor = themeColor(theme.ColorNameSeparator)
		for i := range good {
			good[i].FillColor = themeColor(theme.ColorNamePrimary)
			bad[i].FillColor = themeColor(theme.ColorNameError)
		}
		r.layout(c.Size())
	}
	r.paint()
	return r
}
