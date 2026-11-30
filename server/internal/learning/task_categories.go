package learning

import (
	"strconv"
	"strings"
)

// taskClosedSQL 与所有任务分类、安排汇总、分页元数据共用同一关闭判定。
const taskClosedSQL = `(EXISTS(SELECT 1 FROM public.learning_courses tc
 WHERE tc.id=t.course_id AND tc.user_id=t.user_id AND tc.platform_state='closed')
 OR EXISTS(SELECT 1 FROM public.learning_chapters tch JOIN public.learning_courses tc
 ON tc.id=tch.course_id AND tc.user_id=tch.user_id
 WHERE tch.user_id=t.user_id AND tch.course_id=t.course_id AND tch.external_id=t.chapter_external_id
 AND tch.snapshot_version=tc.snapshot_version AND tch.availability='closed')
 OR EXISTS(SELECT 1 FROM public.learning_task_point_availability tv
 WHERE tv.user_id=t.user_id AND tv.course_id=t.course_id AND tv.chapter_external_id=t.chapter_external_id
 AND tv.task_point_id=t.task_point_id AND tv.cycle_key=t.cycle_key AND tv.availability='closed')
 OR t.last_error_code IN ('quiz_closed','course_closed','chapter_closed'))`

const taskCategorySQL = `(CASE WHEN t.state IN ('confirmed','cancelled') THEN 'history'
 WHEN ` + taskClosedSQL + ` THEN 'closed'
 WHEN t.state IN ('needs_attention','failed') THEN 'attention' ELSE 'current' END)`

// 当前版本的绑定还必须符合该版本的课程、任务类型和稳定章节范围。
const taskMatchesRevisionSQL = `t.course_id=ANY(r.course_ids) AND t.task_kind=ANY(r.task_types)
 AND (r.scope_kind='all' OR EXISTS(SELECT 1 FROM public.learning_chapters sc
 WHERE sc.id=ANY(r.chapter_ids) AND sc.course_id=t.course_id
 AND sc.user_id=t.user_id AND sc.external_id=t.chapter_external_id))`

func currentTaskBindingClause(planArg string) string {
	return `EXISTS(SELECT 1 FROM public.learning_plan_task_bindings b
 JOIN public.learning_plans p ON p.id=b.plan_id AND p.user_id=b.user_id
 JOIN public.learning_plan_revisions r ON r.id=p.current_revision_id AND r.user_id=p.user_id
 WHERE b.task_id=t.id AND b.user_id=t.user_id AND b.plan_revision_id=p.current_revision_id
 AND p.id=` + planArg + `::uuid AND ` + taskMatchesRevisionSQL + `)`
}

// categoryFilterClause 将分类条件展开为可直接命中 (user_id, state) 索引的谓词，与 taskCategorySQL 严格等价。
func categoryFilterClause(category string) string {
	switch category {
	case "history":
		return `t.state IN ('confirmed','cancelled')`
	case "closed":
		return `(t.state NOT IN ('confirmed','cancelled') AND ` + taskClosedSQL + `)`
	case "attention":
		return `(t.state IN ('needs_attention','failed') AND NOT ` + taskClosedSQL + `)`
	case "current":
		return `(t.state NOT IN ('confirmed','cancelled','needs_attention','failed') AND NOT ` + taskClosedSQL + `)`
	default:
		return "false"
	}
}

type TaskPageMetadata struct {
	PlanRevisionID string           `json:"plan_revision_id"`
	Category       string           `json:"category"`
	Progress       PlanProgressView `json:"progress"`
}

// buildTaskFilterClauses 按实际非空筛选动态拼接 SQL 条件与参数，避免空串 OR 分支导致 PostgreSQL Generic Plan 放弃索引。
func buildTaskFilterClauses(owner string, states []string, filter TaskFilter) ([]string, []any) {
	clauses := make([]string, 0, 5)
	args := make([]any, 0, 5)
	addArg := func(value any) string {
		args = append(args, value)
		return "$" + strconv.Itoa(len(args))
	}
	if owner != "" {
		clauses = append(clauses, "t.user_id = "+addArg(owner)+"::uuid")
	}
	if len(states) > 0 {
		clauses = append(clauses, "t.state = ANY("+addArg(states)+"::text[])")
	}
	if filter.CourseID != "" {
		clauses = append(clauses, "t.course_id = "+addArg(filter.CourseID)+"::uuid")
	}
	planArg := ""
	if filter.PlanID != "" {
		planArg = addArg(filter.PlanID)
		if filter.Category != "" {
			clauses = append(clauses, currentTaskBindingClause(planArg))
		} else {
			clauses = append(clauses, "EXISTS (SELECT 1 FROM public.learning_plan_task_bindings b WHERE b.task_id = t.id AND b.plan_id = "+planArg+"::uuid)")
		}
	}
	if filter.Actionable {
		clauses = append(clauses, actionableTaskClause(planArg))
	}
	return clauses, args
}

func joinTaskWhere(clauses []string) string {
	if len(clauses) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(clauses, " AND ")
}
