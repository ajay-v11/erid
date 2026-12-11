package plans

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/ajay-v11/erid/server/api"
)

const goalColumns = `id, name, colour, icon, position, archived`
const itemColumns = `id, goal_id, parent_id, title, kind, notes, units, weekly_target, position, done_at`

func scanGoal(row scanner) (api.PlansGoal, error) {
	var g api.PlansGoal
	err := row.Scan(&g.Id, &g.Name, &g.Colour, &g.Icon, &g.Order, &g.Archived)
	g.Roadmap = []api.PlansRoadmapItem{}
	return g, err
}

func scanItem(row scanner) (api.PlansRoadmapItem, error) {
	var i api.PlansRoadmapItem
	err := row.Scan(&i.Id, &i.GoalId, &i.ParentId, &i.Title, &i.Kind, &i.Notes, &i.Units, &i.WeeklyTarget, &i.Order, &i.DoneAt)
	return i, err
}

func (w work) goals(id int64) ([]api.PlansGoal, error) {
	rows, err := w.rows(`SELECT `+goalColumns+` FROM plans_goals WHERE (?1 = 0 OR id = ?1) ORDER BY position, id`, id)
	goals, err := collect(rows, err, scanGoal)
	if err != nil {
		return nil, err
	}
	rows, err = w.rows(`SELECT `+itemColumns+` FROM plans_roadmap_items
		WHERE retired = 0 AND (?1 = 0 OR goal_id = ?1) ORDER BY position, id`, id)
	items, err := collect(rows, err, scanItem)
	if err != nil {
		return nil, err
	}
	byGoal := make(map[int64]*api.PlansGoal, len(goals))
	for i := range goals {
		byGoal[goals[i].Id] = &goals[i]
	}
	children := make(map[int64]api.PlansScore)
	for _, item := range items {
		done := boolCount(item.DoneAt != nil)
		if item.ParentId == nil {
			g := byGoal[item.GoalId]
			g.Progress = score(g.Progress.Committed+1, g.Progress.Achieved+done)
			continue
		}
		p := children[*item.ParentId]
		children[*item.ParentId] = score(p.Committed+1, p.Achieved+done)
	}
	for _, item := range items {
		item.Progress = children[item.Id]
		if item.Progress.Committed == 0 {
			item.Progress = score(1, boolCount(item.DoneAt != nil))
		}
		g := byGoal[item.GoalId]
		g.Roadmap = append(g.Roadmap, item)
	}
	return goals, nil
}

func (w work) goal(id int64) (api.PlansGoal, error) {
	goals, err := w.goals(id)
	if err != nil {
		return api.PlansGoal{}, err
	}
	if len(goals) == 0 {
		return api.PlansGoal{}, sql.ErrNoRows
	}
	return goals[0], nil
}

func listGoals(w work, _ *http.Request) (any, error) { return w.goals(0) }

func getGoal(w work, r *http.Request) (any, error) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	return w.goal(id)
}

func goalInput(r *http.Request) (api.PlansGoalInput, error) {
	in, err := body[api.PlansGoalInput](r)
	if err != nil {
		return in, err
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Colour = strings.TrimSpace(in.Colour)
	in.Icon = strings.TrimSpace(in.Icon)
	if in.Name == "" || !textOK(in.Name, 120) || in.Colour == "" || !textOK(in.Colour, 32) ||
		in.Icon == "" || !textOK(in.Icon, 64) || value(in.Order, 0) < 0 || value(in.Order, 0) > 1_000_000_000 {
		return in, invalid("valid goal name, colour, icon and order are required")
	}
	return in, nil
}

func createGoal(w work, r *http.Request) (any, error) {
	in, err := goalInput(r)
	if err != nil {
		return nil, err
	}
	return scanGoal(w.row(`INSERT INTO plans_goals (name, colour, icon, position, archived)
		VALUES (?, ?, ?, coalesce(?, (SELECT coalesce(max(position)+1, 0) FROM plans_goals)), ?)
		RETURNING `+goalColumns, in.Name, in.Colour, in.Icon, in.Order, value(in.Archived, false)))
}

func updateGoal(w work, r *http.Request) (any, error) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	in, err := goalInput(r)
	if err != nil {
		return nil, err
	}
	err = w.row(`UPDATE plans_goals SET name = ?, colour = ?, icon = ?, position = coalesce(?, position),
		archived = coalesce(?, archived) WHERE id = ? RETURNING id`,
		in.Name, in.Colour, in.Icon, in.Order, in.Archived, id).Scan(&id)
	if err != nil {
		return nil, err
	}
	return w.goal(id)
}

func archiveGoal(w work, r *http.Request) (any, error) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	if _, err := body[api.Empty](r); err != nil {
		return nil, err
	}
	return nil, w.exec(`UPDATE plans_goals SET archived = 1 WHERE id = ?`, id)
}

type roadmapLine struct {
	title, kind string
	parent      int
	notes       *string
	units       *int
	weekly      *int
}

func roadmapLines(r *http.Request) ([]roadmapLine, error) {
	in, err := body[struct {
		Text          *string   `json:"text"`
		Kinds         *[]string `json:"kinds"`
		Parents       *[]int    `json:"parents"`
		Notes         *[]string `json:"notes"`
		Units         *[]int    `json:"units"`
		WeeklyTargets *[]int    `json:"weekly_targets"`
	}](r)
	if err != nil {
		return nil, err
	}
	if in.Text == nil {
		return nil, invalid("roadmap text is required")
	}
	var lines []roadmapLine
	for _, raw := range strings.Split(*in.Text, "\n") {
		if title := strings.TrimSpace(raw); title != "" {
			if !textOK(title, 240) || len(lines) >= 500 {
				return nil, invalid("roadmaps support up to 500 lines of 240 characters")
			}
			lines = append(lines, roadmapLine{title: title, kind: "topic"})
		}
	}
	if !aligned(in.Kinds, len(lines)) || !aligned(in.Parents, len(lines)) || !aligned(in.Notes, len(lines)) ||
		!aligned(in.Units, len(lines)) || !aligned(in.WeeklyTargets, len(lines)) {
		return nil, invalid("roadmap metadata must align with nonblank lines")
	}
	for i := range lines {
		if in.Kinds != nil {
			lines[i].kind = strings.TrimSpace((*in.Kinds)[i])
			if lines[i].kind == "" || !textOK(lines[i].kind, 40) {
				return nil, invalid("invalid roadmap item kind")
			}
		}
		if in.Parents != nil {
			lines[i].parent = (*in.Parents)[i]
			if lines[i].parent < 0 || lines[i].parent > i {
				return nil, invalid("a parent must be an earlier roadmap line")
			}
		}
		if in.Notes != nil {
			notes := (*in.Notes)[i]
			if !textOK(notes, 1000) {
				return nil, invalid("invalid roadmap item notes")
			}
			lines[i].notes = &notes
		}
		if in.Units != nil {
			lines[i].units = &(*in.Units)[i]
		}
		if in.WeeklyTargets != nil {
			lines[i].weekly = &(*in.WeeklyTargets)[i]
		}
		units, weekly := value(lines[i].units, 0), value(lines[i].weekly, 0)
		if units < 0 || units > 10000 || weekly < 0 || weekly > 10000 {
			return nil, invalid("roadmap counts must be between 0 and 10000")
		}
	}
	return lines, nil
}

func aligned[T any](values *[]T, length int) bool {
	return values == nil || len(*values) == length
}

type roadmapKey struct {
	parent int64
	title  string
}

func replaceRoadmap(w work, r *http.Request) (any, error) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	lines, err := roadmapLines(r)
	if err != nil {
		return nil, err
	}
	if err := w.row(`SELECT id FROM plans_goals WHERE id = ?`, id).Scan(&id); err != nil {
		return nil, err
	}
	rows, err := w.rows(`SELECT `+itemColumns+` FROM plans_roadmap_items WHERE goal_id = ?
		ORDER BY retired, position, id`, id)
	old, err := collect(rows, err, scanItem)
	if err != nil {
		return nil, err
	}
	matches := make(map[roadmapKey][]int64)
	byTitle := make(map[string][]int64)
	for _, item := range old {
		key := roadmapKey{value(item.ParentId, 0), item.Title}
		matches[key] = append(matches[key], item.Id)
		byTitle[item.Title] = append(byTitle[item.Title], item.Id)
	}
	if err := w.exec(`UPDATE plans_roadmap_items SET retired = 1 WHERE goal_id = ? AND retired = 0`, id); err != nil {
		return nil, err
	}
	ids := make([]int64, len(lines)+1)
	used := make(map[int64]bool)
	firstUnused := func(candidates []int64) int64 {
		for _, candidate := range candidates {
			if !used[candidate] {
				return candidate
			}
		}
		return 0
	}
	for index, line := range lines {
		parent := ids[line.parent]
		key := roadmapKey{parent, line.title}
		match := firstUnused(matches[key])
		if match == 0 {
			match = firstUnused(byTitle[line.title])
		}
		if match != 0 {
			ids[index+1], used[match] = match, true
			err = w.exec(`UPDATE plans_roadmap_items SET parent_id = nullif(?, 0), kind = ?, position = ?, retired = 0,
				notes = nullif(coalesce(?, notes), ''), units = nullif(coalesce(?, units), 0),
				weekly_target = nullif(coalesce(?, weekly_target), 0) WHERE id = ?`,
				parent, line.kind, index, line.notes, line.units, line.weekly, match)
		} else {
			err = w.row(`INSERT INTO plans_roadmap_items (goal_id, parent_id, title, kind, position, notes, units, weekly_target)
				VALUES (?, nullif(?, 0), ?, ?, ?, nullif(?, ''), nullif(?, 0), nullif(?, 0)) RETURNING id`,
				id, parent, line.title, line.kind, index, line.notes, line.units, line.weekly).Scan(&ids[index+1])
		}
		if err != nil {
			return nil, err
		}
	}
	return w.goal(id)
}

func doneInput(r *http.Request) (bool, error) {
	in, err := body[struct {
		Done *bool `json:"done"`
	}](r)
	if err != nil {
		return false, err
	}
	if in.Done == nil {
		return false, invalid("done is required")
	}
	return *in.Done, nil
}

func setRoadmapDone(w work, r *http.Request) (any, error) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	done, err := doneInput(r)
	if err != nil {
		return nil, err
	}
	var goalID int64
	err = w.row(`UPDATE plans_roadmap_items SET
		done_at = CASE WHEN ?1 THEN coalesce(done_at, ?2) END,
		done_day = CASE WHEN ?1 THEN coalesce(done_day, ?3) END
		WHERE id = ?4 AND retired = 0 RETURNING goal_id`, done, w.now.Unix(), dayKey(w.now), id).Scan(&goalID)
	if err != nil {
		return nil, err
	}
	goal, err := w.goal(goalID)
	if err != nil {
		return nil, err
	}
	for _, item := range goal.Roadmap {
		if item.Id == id {
			return item, nil
		}
	}
	return nil, sql.ErrNoRows
}

func (w work) goalForItem(id int64, allowRetired bool) (int64, error) {
	var goalID int64
	err := w.row(`SELECT goal_id FROM plans_roadmap_items WHERE id = ? AND (retired = 0 OR ?)`,
		id, allowRetired).Scan(&goalID)
	if errors.Is(err, sql.ErrNoRows) {
		err = invalid("unknown roadmap item")
	}
	return goalID, err
}
