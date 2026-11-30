package learning

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

// taskCategoryLateralSQL 每行只计算一次任务分类，避免在多个 FILTER 子句中重复展开关闭子查询并触发 PostgreSQL 高代价 JIT。
const taskCategoryLateralSQL = ` CROSS JOIN LATERAL (SELECT ` + taskCategorySQL + ` AS category) task_cat`

const taskProgressTotalsSQL = `count(*),count(*) FILTER(WHERE t.state='confirmed'),
 count(*) FILTER(WHERE task_cat.category='current'),
 count(*) FILTER(WHERE task_cat.category='attention'),
 count(*) FILTER(WHERE task_cat.category='closed'),
 count(*) FILTER(WHERE t.state='cancelled')`

func populateTaskPageMetadata(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, owner string, filter TaskFilter, whereClause string, whereArgs []any, page *Page[TaskSummary]) error {
	meta := &TaskPageMetadata{Category: filter.Category}
	if filter.PlanID != "" {
		planQuery := `SELECT p.current_revision_id::text FROM public.learning_plans p WHERE p.id = $1::uuid`
		planArgs := []any{filter.PlanID}
		if owner != "" {
			planQuery += ` AND p.user_id = $2::uuid`
			planArgs = append(planArgs, owner)
		}
		if err := q.QueryRow(ctx, planQuery, planArgs...).Scan(&meta.PlanRevisionID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errNotFound
			}
			return errServiceUnavailable
		}
	}
	query := `SELECT ` + taskProgressTotalsSQL + ` FROM public.learning_tasks t` + taskCategoryLateralSQL + whereClause
	if err := q.QueryRow(ctx, query, whereArgs...).Scan(
		&meta.Progress.Total, &meta.Progress.Completed, &meta.Progress.Active, &meta.Progress.Attention, &meta.Progress.Closed, &meta.Progress.Cancelled); err != nil {
		return errServiceUnavailable
	}
	meta.Progress.Percent = planProgressPercent(meta.Progress)
	total := meta.Progress.Active
	switch filter.Category {
	case "attention":
		total = meta.Progress.Attention
	case "closed":
		total = meta.Progress.Closed
	case "history":
		total = meta.Progress.Completed + meta.Progress.Cancelled
	}
	page.TotalCount = &total
	page.TaskMeta = meta
	return nil
}

func taskCursorScope(owner string, filter TaskFilter, revision string) string {
	body, _ := json.Marshal([]any{owner, filter.PlanID, revision, filter.CourseID, filter.Category, filter.Actionable, filter.States})
	digest := sha256.Sum256(body)
	return hex.EncodeToString(digest[:])
}
func splitTaskCursor(value, category string) (string, string, error) {
	if value == "" || category == "" {
		return value, "", nil
	}
	parts := strings.Split(value, ".")
	if len(parts) != 2 || len(parts[1]) != 64 {
		return "", "", validation("任务分页游标无效")
	}
	if _, err := hex.DecodeString(parts[1]); err != nil {
		return "", "", validation("任务分页游标无效")
	}
	return parts[0], parts[1], nil
}
