package ui_test

import (
	"testing"
	"time"

	"github.com/riversoong/matrix/internal/model"
)

func TestStatsPageMetricsAndLayout(t *testing.T) {
	m, repo := newModel(t)
	now := time.Now()
	day := func(offset int) *time.Time {
		d := now.AddDate(0, 0, offset)
		return &d
	}
	tasks := []model.Task{
		{Title: "Overdue urgent", Quadrant: model.Q1, Due: day(-2)},
		{Title: "Scheduled", Quadrant: model.Q2},
		{Title: "Done today", Quadrant: model.Q3, Done: true, CompletedAt: day(0)},
		{Title: "Done 3 days ago", Quadrant: model.Q4, Done: true, CompletedAt: day(-3)},
		{Title: "Done 10 days ago", Quadrant: model.Q2, Done: true, CompletedAt: day(-10)},
	}
	for i := range tasks {
		if err := repo.Create(&tasks[i]); err != nil {
			t.Fatal(err)
		}
	}
	d := newPageDriver(t, m, 720, 520) // minimum supported window
	d.click("统计")
	d.repaint()

	for _, label := range []string{
		"统计", "总计", "已完成", "待办", "已逾期", "完成率", "60%",
		"各象限分布", "近 7 天", "完成数: 2",
	} {
		if !d.hasLabel(label) {
			t.Fatalf("stats view is missing label %q", label)
		}
	}
	assertCleanLayout(d)

	// Switch to English and re-check the long quadrant labels at the min window.
	d.click("设置")
	d.repaint()
	d.click("En")
	d.repaint()
	d.click("Stats")
	d.repaint()
	for _, label := range []string{"Total", "Overdue", "Completion", "By quadrant", "Last 7 days", "Not Urgent, Not Important"} {
		if !d.hasLabel(label) {
			t.Fatalf("English stats view is missing label %q", label)
		}
	}
	assertCleanLayout(d)
}

func TestStatsLastSevenCalendarDays(t *testing.T) {
	m, repo := newModel(t)
	now := time.Now()
	day := func(offset int) *time.Time {
		d := now.AddDate(0, 0, offset)
		return &d
	}
	// Offsets -6, -1 and 0 fall in the last seven calendar days; -10, -7 and
	// the future +1 must be excluded.
	for _, offset := range []int{-10, -7, -6, -1, 0, 1} {
		task := model.Task{Title: "done", Quadrant: model.Q2, Done: true, CompletedAt: day(offset)}
		if err := repo.Create(&task); err != nil {
			t.Fatal(err)
		}
	}
	d := newPageDriver(t, m, 1200, 800)
	d.click("统计")
	d.repaint()
	if !d.hasLabel("完成数: 3") {
		t.Fatal("last-7-days completion count should be 3")
	}
	assertCleanLayout(d)
}
