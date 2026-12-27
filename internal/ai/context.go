package ai

import (
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/riversoong/matrix/internal/model"
	"github.com/riversoong/matrix/internal/settings"
	"github.com/riversoong/matrix/internal/store"
)

// KeyContext is the settings key holding the user's personal and team context.
const KeyContext = settings.KeyAIContext

// StarsMax is the full score of every recommendation dimension.
const StarsMax = 10

// AcceptThreshold is the minimum overall score for an unqualified "Use" action.
// Below it the UI weakens adoption and asks for more task details.
const AcceptThreshold = 7

// Context is the user-editable "soul" behind classification: who I am, who does
// what on the team, and the conventions that decide whether work stays with me
// or is delegated. The same context is shared with the desktop suggestion flow
// and exposed to external agents through MCP's matrix_overview tool.
type Context struct {
	Role        string `json:"role"`
	Team        string `json:"team"`
	Conventions string `json:"conventions"`
}

// Empty reports whether no context has been configured yet.
func (c Context) Empty() bool {
	return strings.TrimSpace(c.Role) == "" &&
		strings.TrimSpace(c.Team) == "" &&
		strings.TrimSpace(c.Conventions) == ""
}

// LoadContext restores the persisted context, returning a zero value when unset.
func LoadContext(repo store.Repository) Context {
	var c Context
	if v, err := repo.Setting(KeyContext); err == nil && v != "" {
		_ = json.Unmarshal([]byte(v), &c)
	}
	c.Role = strings.TrimSpace(c.Role)
	c.Team = strings.TrimSpace(c.Team)
	c.Conventions = strings.TrimSpace(c.Conventions)
	return c
}

// SaveContext persists the user's role and team context.
func SaveContext(repo store.Repository, c Context) error {
	c.Role = strings.TrimSpace(c.Role)
	c.Team = strings.TrimSpace(c.Team)
	c.Conventions = strings.TrimSpace(c.Conventions)
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return repo.SetSetting(KeyContext, string(data))
}

// OwnerLoad is the live backlog of one @owner tag.
type OwnerLoad struct {
	Name           string `json:"name"`
	Pending        int    `json:"pending"`
	Q1             int    `json:"q1"`
	Overdue        int    `json:"overdue"`
	Completed7Days int    `json:"completed_7d"`
}

// Workload summarises everyone's backlog so delegation can favour someone who
// is not already drowning in urgent or overdue work.
type Workload struct {
	Owners []OwnerLoad `json:"owners"`
}

// Owners extracts the @mention names attached to a task's tags.
func Owners(tags []model.Tag) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		name := NormalizeOwner(t.Name)
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// NormalizeOwner strips a leading @ and treats "我"/"自己"/"me" as no owner.
func NormalizeOwner(name string) string {
	name = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name), "@"))
	switch strings.ToLower(name) {
	case "", "我", "自己", "me", "myself":
		return ""
	}
	return name
}

// ComputeWorkload derives each @owner's active backlog and recent throughput
// from the repository. Only pending tasks contribute to Q1 and overdue counts;
// completed tasks contribute to the seven-day completion count.
func ComputeWorkload(repo store.Repository, now time.Time) Workload {
	tasks, err := repo.All()
	if err != nil {
		return Workload{}
	}
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	weekAgo := now.Add(-7 * 24 * time.Hour)
	byOwner := map[string]*OwnerLoad{}
	entry := func(name string) *OwnerLoad {
		o := byOwner[name]
		if o == nil {
			o = &OwnerLoad{Name: name}
			byOwner[name] = o
		}
		return o
	}
	for _, t := range tasks {
		owners := Owners(t.Tags)
		if len(owners) == 0 {
			continue
		}
		if !t.Done {
			for _, name := range owners {
				o := entry(name)
				o.Pending++
				if t.Quadrant == model.Q1 {
					o.Q1++
				}
				if t.Due != nil && t.Due.Before(dayStart) {
					o.Overdue++
				}
			}
		} else if t.CompletedAt != nil && !t.CompletedAt.Before(weekAgo) {
			for _, name := range owners {
				entry(name).Completed7Days++
			}
		}
	}
	out := Workload{Owners: make([]OwnerLoad, 0, len(byOwner))}
	for _, o := range byOwner {
		out.Owners = append(out.Owners, *o)
	}
	sort.Slice(out.Owners, func(i, j int) bool {
		a, b := out.Owners[i], out.Owners[j]
		if a.Pending != b.Pending {
			return a.Pending > b.Pending
		}
		if a.Q1 != b.Q1 {
			return a.Q1 > b.Q1
		}
		return a.Name < b.Name
	})
	return out
}
