package mcp

import (
	"fmt"
	"strings"

	"github.com/riversoong/matrix/internal/model"
)

// quadrantGuide is the single source of truth for the quadrant names and
// suggested actions exposed to agents. Tool schemas, task views, overview and
// the planning guide all derive from this table so they never drift apart.
type quadrantGuide struct {
	Name     string // e.g. 重要且紧急
	Action   string // e.g. 立即做
	Strategy string // concrete examples used in overview
}

// quadrantInfo is the JSON shape exposed in overview and task views.
type quadrantInfo struct {
	Name     string `json:"name"`
	Strategy string `json:"strategy"`
}

var quadrantGuides = map[model.Quadrant]quadrantGuide{
	model.Q1: {"重要且紧急", "立即做", "危机、截止日逼近的任务"},
	model.Q2: {"重要不紧急", "排期做", "规划、成长、预防性工作"},
	model.Q3: {"紧急不重要", "授权做", "干扰、部分会议与邮件"},
	model.Q4: {"不紧急不重要", "尽量不做", "琐事、消遣"},
}

func quadrantStrategy(q model.Quadrant) quadrantInfo {
	g, ok := quadrantGuides[q]
	if !ok {
		return quadrantInfo{}
	}
	return quadrantInfo{
		Name:     g.Name,
		Strategy: g.Action + "：" + g.Strategy,
	}
}

func quadrantSchemaDescription() string {
	parts := make([]string, 0, len(model.Quadrants))
	for _, q := range model.Quadrants {
		g := quadrantGuides[q]
		parts = append(parts, fmt.Sprintf("%d=%s(%s)", int(q), g.Name, g.Action))
	}
	return strings.Join(parts, ", ")
}

func planGuide() string {
	parts := make([]string, 0, len(model.Quadrants))
	for _, q := range model.Quadrants {
		g := quadrantGuides[q]
		parts = append(parts, fmt.Sprintf("%s%s(Q%d)", g.Name, g.Action, int(q)))
	}
	return "按「重要×紧急」分类：" + strings.Join(parts, "，") +
		"。优先清理逾期与 Q1，再为 Q2 安排截止日期。分工时参考 ai_context 与 workload，按 @负责人 标签统计积压，只做建议不擅自指派。"
}
