// Tool dispatch and implementations backed by the task repository.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/riversoong/matrix/internal/ai"
	"github.com/riversoong/matrix/internal/model"
)

func decodeArgs(args map[string]any, dst any) error {
	if args == nil {
		args = map[string]any{}
	}
	b, err := json.Marshal(args)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dst)
}

func (s *Server) callTool(ctx context.Context, name string, args map[string]any) CallResult {
	if err := ctx.Err(); err != nil {
		return errorResult(err)
	}
	spec, ok := toolIndex[name]
	if !ok {
		return errorResult(fmt.Errorf("unknown tool: %s", name))
	}
	result, err := spec.handle(s, ctx, args)
	if err != nil {
		return errorResult(err)
	}
	if err := ctx.Err(); err != nil {
		return errorResult(err)
	}
	return textResult(result)
}

// taskView is the JSON shape returned for a task.
type taskView struct {
	ID          int64    `json:"id"`
	Title       string   `json:"title"`
	Notes       string   `json:"notes"`
	Quadrant    int      `json:"quadrant"`
	QuadrantKey string   `json:"quadrant_name"`
	Done        bool     `json:"done"`
	Due         string   `json:"due,omitempty"`
	Tags        []string `json:"tags"`
	Position    float64  `json:"position"`
	CreatedAt   string   `json:"created_at,omitempty"`
	UpdatedAt   string   `json:"updated_at,omitempty"`
	CompletedAt string   `json:"completed_at,omitempty"`
}

func view(t model.Task) taskView {
	v := taskView{
		ID:          t.ID,
		Title:       t.Title,
		Notes:       t.Notes,
		Quadrant:    int(t.Quadrant),
		QuadrantKey: quadrantStrategy(t.Quadrant).Name,
		Done:        t.Done,
		Position:    t.Position,
	}
	if t.Due != nil {
		v.Due = t.Due.Format("2006-01-02")
	}
	if !t.CreatedAt.IsZero() {
		v.CreatedAt = t.CreatedAt.Format(time.RFC3339)
	}
	if !t.UpdatedAt.IsZero() {
		v.UpdatedAt = t.UpdatedAt.Format(time.RFC3339)
	}
	if t.CompletedAt != nil {
		v.CompletedAt = t.CompletedAt.Format(time.RFC3339)
	}
	for _, tag := range t.Tags {
		v.Tags = append(v.Tags, tag.Name)
	}
	return v
}

func parseQuadrant(q int) (model.Quadrant, error) {
	if q < int(model.Q1) || q > int(model.Q4) {
		return model.QNone, fmt.Errorf("quadrant must be 1..4, got %d", q)
	}
	return model.Quadrant(q), nil
}

func parseDue(s string) (*time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	normalized := strings.NewReplacer("/", "-", ".", "-").Replace(s)
	t, err := time.ParseInLocation("2006-01-02", normalized, time.Local)
	if err != nil {
		return nil, fmt.Errorf("invalid due date %q: want YYYY-MM-DD", s)
	}
	return &t, nil
}

func syncTags(ctx context.Context, s *Server, id int64, wanted []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	current, err := s.repo.Get(id)
	if err != nil {
		return err
	}
	existing := map[string]bool{}
	for _, t := range current.Tags {
		existing[t.Name] = true
	}
	next := map[string]bool{}
	for _, name := range wanted {
		if err := ctx.Err(); err != nil {
			return err
		}
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		next[name] = true
		if !existing[name] {
			if err := s.repo.AttachTag(id, name); err != nil {
				return err
			}
		}
	}
	for name := range existing {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !next[name] {
			if err := s.repo.DetachTag(id, name); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Server) overview(ctx context.Context, _ map[string]any) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	tasks, err := s.repo.All()
	if err != nil {
		return nil, err
	}
	tags, err := s.repo.Tags()
	if err != nil {
		return nil, err
	}
	today := time.Now()
	dayStart := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, today.Location())

	type counts struct {
		Total   int `json:"total"`
		Pending int `json:"pending"`
		Done    int `json:"done"`
	}
	byQuadrant := map[string]counts{}
	for _, q := range model.Quadrants {
		byQuadrant[fmt.Sprint(int(q))] = counts{}
	}
	var overdue, dueToday int
	for _, t := range tasks {
		c := byQuadrant[fmt.Sprint(int(t.Quadrant))]
		c.Total++
		if t.Done {
			c.Done++
		} else {
			c.Pending++
			if t.Due != nil {
				switch {
				case t.Due.Before(dayStart):
					overdue++
				case t.Due.Equal(dayStart):
					dueToday++
				}
			}
		}
		byQuadrant[fmt.Sprint(int(t.Quadrant))] = c
	}
	quadrants := map[string]any{}
	for _, q := range model.Quadrants {
		info := quadrantStrategy(q)
		quadrants[fmt.Sprint(int(q))] = map[string]any{
			"name":     info.Name,
			"strategy": info.Strategy,
			"total":    byQuadrant[fmt.Sprint(int(q))].Total,
			"pending":  byQuadrant[fmt.Sprint(int(q))].Pending,
			"done":     byQuadrant[fmt.Sprint(int(q))].Done,
		}
	}
	tagNames := make([]string, 0, len(tags))
	for _, tag := range tags {
		tagNames = append(tagNames, tag.Name)
	}
	return map[string]any{
		"total":      len(tasks),
		"pending":    len(tasks) - countDone(tasks),
		"done":       countDone(tasks),
		"overdue":    overdue,
		"due_today":  dueToday,
		"quadrants":  quadrants,
		"tags":       tagNames,
		"ai_context": ai.LoadContext(s.repo),
		"workload":   ai.ComputeWorkload(s.repo, today),
		"plan_guide": planGuide(),
	}, nil
}

func countDone(tasks []model.Task) int {
	n := 0
	for _, t := range tasks {
		if t.Done {
			n++
		}
	}
	return n
}

func (s *Server) listTasks(ctx context.Context, args map[string]any) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var p struct {
		Quadrant int    `json:"quadrant"`
		Done     *bool  `json:"done"`
		Tag      string `json:"tag"`
		Query    string `json:"query"`
	}
	if err := decodeArgs(args, &p); err != nil {
		return nil, err
	}
	q := model.QNone
	if p.Quadrant != 0 {
		var err error
		q, err = parseQuadrant(p.Quadrant)
		if err != nil {
			return nil, err
		}
	}
	tasks, err := s.repo.Search(p.Query, q, p.Tag)
	if err != nil {
		return nil, err
	}
	out := make([]taskView, 0, len(tasks))
	for _, t := range tasks {
		if p.Done != nil && t.Done != *p.Done {
			continue
		}
		out = append(out, view(t))
	}
	return map[string]any{"count": len(out), "tasks": out}, nil
}

func (s *Server) getTask(ctx context.Context, args map[string]any) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var p struct {
		ID int64 `json:"id"`
	}
	if err := decodeArgs(args, &p); err != nil {
		return nil, err
	}
	t, err := s.repo.Get(p.ID)
	if err != nil {
		return nil, err
	}
	return view(t), nil
}

type createInput struct {
	Title    string   `json:"title"`
	Quadrant int      `json:"quadrant"`
	Notes    string   `json:"notes"`
	Due      *string  `json:"due"`
	Tags     []string `json:"tags"`
}

func buildTask(input createInput) (model.Task, error) {
	t := model.Task{Title: strings.TrimSpace(input.Title), Notes: input.Notes}
	if t.Title == "" {
		return t, model.ErrEmptyTitle
	}
	q, err := parseQuadrant(input.Quadrant)
	if err != nil {
		return t, err
	}
	t.Quadrant = q
	if input.Due != nil {
		due, err := parseDue(*input.Due)
		if err != nil {
			return t, err
		}
		t.Due = due
	}
	return t, nil
}

func (s *Server) create(ctx context.Context, input createInput) (model.Task, error) {
	if err := ctx.Err(); err != nil {
		return model.Task{}, err
	}
	t, err := buildTask(input)
	if err != nil {
		return t, err
	}
	if err := s.repo.CreateAtEnd(&t, input.Tags); err != nil {
		return t, err
	}
	return s.repo.Get(t.ID)
}

func (s *Server) createTask(ctx context.Context, args map[string]any) (any, error) {
	var input createInput
	if err := decodeArgs(args, &input); err != nil {
		return nil, err
	}
	t, err := s.create(ctx, input)
	if err != nil {
		return nil, err
	}
	return view(t), nil
}

func (s *Server) updateTask(ctx context.Context, args map[string]any) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var raw map[string]json.RawMessage
	b, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, err
	}
	var p struct {
		ID       int64    `json:"id"`
		Title    *string  `json:"title"`
		Notes    *string  `json:"notes"`
		Quadrant *int     `json:"quadrant"`
		Due      *string  `json:"due"`
		Done     *bool    `json:"done"`
		Tags     []string `json:"tags"`
		Position *float64 `json:"position"`
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, err
	}
	t, err := s.repo.Get(p.ID)
	if err != nil {
		return nil, err
	}
	if p.Title != nil {
		t.Title = strings.TrimSpace(*p.Title)
	}
	if p.Notes != nil {
		t.Notes = *p.Notes
	}
	if p.Quadrant != nil {
		q, err := parseQuadrant(*p.Quadrant)
		if err != nil {
			return nil, err
		}
		t.Quadrant = q
	}
	if _, ok := raw["due"]; ok {
		if p.Due == nil || strings.TrimSpace(*p.Due) == "" {
			t.Due = nil
		} else {
			due, err := parseDue(*p.Due)
			if err != nil {
				return nil, err
			}
			t.Due = due
		}
	}
	if p.Position != nil {
		t.Position = *p.Position
	}
	if err := s.repo.Update(&t); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p.Done != nil {
		if err := s.repo.SetDone(t.ID, *p.Done, time.Now()); err != nil {
			return nil, err
		}
	}
	if _, ok := raw["tags"]; ok {
		if err := syncTags(ctx, s, t.ID, p.Tags); err != nil {
			return nil, err
		}
	}
	updated, err := s.repo.Get(t.ID)
	if err != nil {
		return nil, err
	}
	return view(updated), nil
}

func (s *Server) setDone(ctx context.Context, args map[string]any) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var p struct {
		ID   int64 `json:"id"`
		Done bool  `json:"done"`
	}
	if err := decodeArgs(args, &p); err != nil {
		return nil, err
	}
	if _, err := s.repo.Get(p.ID); err != nil {
		return nil, err
	}
	if err := s.repo.SetDone(p.ID, p.Done, time.Now()); err != nil {
		return nil, err
	}
	t, err := s.repo.Get(p.ID)
	if err != nil {
		return nil, err
	}
	return view(t), nil
}

func (s *Server) moveTask(ctx context.Context, args map[string]any) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var p struct {
		ID       int64 `json:"id"`
		Quadrant int   `json:"quadrant"`
	}
	if err := decodeArgs(args, &p); err != nil {
		return nil, err
	}
	q, err := parseQuadrant(p.Quadrant)
	if err != nil {
		return nil, err
	}
	if err := s.repo.MoveAtEnd(p.ID, q); err != nil {
		return nil, err
	}
	t, err := s.repo.Get(p.ID)
	if err != nil {
		return nil, err
	}
	return view(t), nil
}

func (s *Server) deleteTask(ctx context.Context, args map[string]any) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var p struct {
		ID int64 `json:"id"`
	}
	if err := decodeArgs(args, &p); err != nil {
		return nil, err
	}
	if _, err := s.repo.Get(p.ID); err != nil {
		return nil, err
	}
	if err := s.repo.Delete(p.ID); err != nil {
		return nil, err
	}
	return map[string]any{"deleted": p.ID}, nil
}

func (s *Server) batchCreate(ctx context.Context, args map[string]any) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var p struct {
		Tasks []createInput `json:"tasks"`
	}
	if err := decodeArgs(args, &p); err != nil {
		return nil, err
	}
	// Validate and store the whole batch in one transaction so a bad task
	// never leaves a partially imported set behind.
	tasks := make([]*model.Task, 0, len(p.Tasks))
	for i, input := range p.Tasks {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		t, err := buildTask(input)
		if err != nil {
			return nil, fmt.Errorf("task[%d]: %w", i, err)
		}
		for _, name := range input.Tags {
			t.Tags = append(t.Tags, model.Tag{Name: strings.TrimSpace(name)})
		}
		tasks = append(tasks, &t)
	}
	if err := s.repo.BatchCreate(tasks); err != nil {
		return nil, err
	}
	created := make([]taskView, 0, len(tasks))
	for _, task := range tasks {
		stored, err := s.repo.Get(task.ID)
		if err != nil {
			return nil, err
		}
		created = append(created, view(stored))
	}
	return map[string]any{"created": len(created), "tasks": created}, nil
}

func (s *Server) listTags(ctx context.Context, _ map[string]any) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	tags, err := s.repo.Tags()
	if err != nil {
		return nil, err
	}
	all, err := s.repo.All()
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, t := range all {
		for _, tag := range t.Tags {
			counts[tag.Name]++
		}
	}
	out := make([]map[string]any, 0, len(tags))
	for _, tag := range tags {
		out = append(out, map[string]any{"name": tag.Name, "count": counts[tag.Name]})
	}
	return map[string]any{"count": len(out), "tags": out}, nil
}
