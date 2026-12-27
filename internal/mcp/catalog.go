// Tool registry advertised by tools/list and dispatched by callTool.
// Adding a tool requires one entry here; quadrant descriptions come from guide.go.
package mcp

import "context"

type toolHandler func(*Server, context.Context, map[string]any) (any, error)

type toolSpec struct {
	name        string
	description string
	inputSchema map[string]any
	handle      toolHandler
}

var (
	quadrantProp = map[string]any{
		"type":        "integer",
		"enum":        []int{1, 2, 3, 4},
		"description": quadrantSchemaDescription(),
	}
	titleProp = map[string]any{"type": "string", "description": "任务标题，不能为空"}
	notesProp = map[string]any{"type": "string", "description": "备注说明"}
	dueProp   = map[string]any{"type": "string", "description": "截止日期 YYYY-MM-DD；留空或 null 表示清除截止日期"}
	tagsProp  = map[string]any{
		"type":        "array",
		"items":       map[string]any{"type": "string"},
		"description": "标签名称列表；不存在的标签会自动创建",
	}
	idProp = map[string]any{"type": "integer", "description": "任务 ID"}
)

func object(props map[string]any, required ...string) map[string]any {
	return map[string]any{"type": "object", "properties": props, "required": required}
}

// toolSpecs is the single source of truth for both the advertised catalog and
// tool dispatch; order matches the order shown to agents.
var toolSpecs = []toolSpec{
	{
		name:        "matrix_overview",
		description: "查看四象限任务的总体分布、逾期与今日到期数量、标签清单及象限分类指引，用于制定计划。",
		inputSchema: object(map[string]any{}),
		handle:      (*Server).overview,
	},
	{
		name:        "list_tasks",
		description: "按象限、完成状态、标签或关键词查询任务。",
		inputSchema: object(map[string]any{
			"quadrant": quadrantProp,
			"done":     map[string]any{"type": "boolean", "description": "按完成状态筛选"},
			"tag":      map[string]any{"type": "string", "description": "按标签精确筛选"},
			"query":    map[string]any{"type": "string", "description": "在标题和备注中搜索"},
		}),
		handle: (*Server).listTasks,
	},
	{
		name:        "get_task",
		description: "按 ID 获取单个任务的完整信息。",
		inputSchema: object(map[string]any{"id": idProp}, "id"),
		handle:      (*Server).getTask,
	},
	{
		name:        "create_task",
		description: "创建一个新任务，可指定象限、备注、截止日期与标签。",
		inputSchema: object(map[string]any{
			"title":    titleProp,
			"quadrant": quadrantProp,
			"notes":    notesProp,
			"due":      dueProp,
			"tags":     tagsProp,
		}, "title", "quadrant"),
		handle: (*Server).createTask,
	},
	{
		name:        "update_task",
		description: "修改已有任务的标题、备注、象限、截止日期、完成状态、标签或排序位置；未提供的字段保持不变。",
		inputSchema: object(map[string]any{
			"id":       idProp,
			"title":    titleProp,
			"notes":    notesProp,
			"quadrant": quadrantProp,
			"due":      dueProp,
			"done":     map[string]any{"type": "boolean"},
			"tags":     tagsProp,
			"position": map[string]any{"type": "number", "description": "象限内排序权重"},
		}, "id"),
		handle: (*Server).updateTask,
	},
	{
		name:        "set_task_done",
		description: "把任务标记为已完成或未完成。",
		inputSchema: object(map[string]any{"id": idProp, "done": map[string]any{"type": "boolean"}}, "id", "done"),
		handle:      (*Server).setDone,
	},
	{
		name:        "move_task",
		description: "将任务移到另一个象限（艾森豪威尔矩阵重新分类），排到该象限末尾。",
		inputSchema: object(map[string]any{"id": idProp, "quadrant": quadrantProp}, "id", "quadrant"),
		handle:      (*Server).moveTask,
	},
	{
		name:        "delete_task",
		description: "按 ID 删除任务及其标签关联。",
		inputSchema: object(map[string]any{"id": idProp}, "id"),
		handle:      (*Server).deleteTask,
	},
	{
		name:        "batch_create_tasks",
		description: "一次批量创建多个任务，适合把一份规划清单导入矩阵。任一条失败会返回已创建的数量与错误。",
		inputSchema: object(map[string]any{
			"tasks": map[string]any{
				"type":  "array",
				"items": object(map[string]any{"title": titleProp, "quadrant": quadrantProp, "notes": notesProp, "due": dueProp, "tags": tagsProp}, "title", "quadrant"),
			},
		}, "tasks"),
		handle: (*Server).batchCreate,
	},
	{
		name:        "list_tags",
		description: "列出所有标签及每个标签下的任务数。",
		inputSchema: object(map[string]any{}),
		handle:      (*Server).listTags,
	},
}

var toolIndex = func() map[string]toolSpec {
	index := make(map[string]toolSpec, len(toolSpecs))
	for _, spec := range toolSpecs {
		index[spec.name] = spec
	}
	return index
}()

// Tools returns the tool catalog advertised to agents.
func (s *Server) Tools() []Tool {
	out := make([]Tool, 0, len(toolSpecs))
	for _, spec := range toolSpecs {
		out = append(out, Tool{
			Name:        spec.name,
			Description: spec.description,
			InputSchema: spec.inputSchema,
		})
	}
	return out
}
