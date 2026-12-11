CREATE TABLE plans_goals (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    colour TEXT NOT NULL,
    icon TEXT NOT NULL,
    position INTEGER NOT NULL CHECK (position >= 0),
    archived INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0, 1))
) STRICT;

CREATE TABLE plans_roadmap_items (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    goal_id INTEGER NOT NULL REFERENCES plans_goals(id),
    parent_id INTEGER REFERENCES plans_roadmap_items(id),
    title TEXT NOT NULL,
    kind TEXT NOT NULL,
    notes TEXT,
    units INTEGER CHECK (units BETWEEN 1 AND 10000),
    weekly_target INTEGER CHECK (weekly_target BETWEEN 1 AND 10000),
    position INTEGER NOT NULL,
    retired INTEGER NOT NULL DEFAULT 0 CHECK (retired IN (0, 1)),
    done_at INTEGER,
    done_day TEXT,
    CHECK ((done_at IS NULL) = (done_day IS NULL))
) STRICT;
CREATE INDEX plans_roadmap_goal ON plans_roadmap_items(goal_id, position, id);
CREATE INDEX plans_roadmap_done_day ON plans_roadmap_items(done_day) WHERE done_day IS NOT NULL;

CREATE TABLE plans_phases (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    start TEXT NOT NULL,
    end TEXT NOT NULL,
    weeks INTEGER NOT NULL CHECK (weeks BETWEEN 1 AND 52),
    targets TEXT NOT NULL CHECK (json_type(targets) = 'array'),
    closed_at INTEGER,
    end_note TEXT
) STRICT;
CREATE UNIQUE INDEX plans_one_open_phase ON plans_phases((1)) WHERE closed_at IS NULL;

CREATE TABLE plans_months (
    month TEXT PRIMARY KEY,
    targets TEXT NOT NULL CHECK (json_type(targets) = 'array'),
    set_at INTEGER NOT NULL
) STRICT;

CREATE TABLE plans_weeks (
    week TEXT PRIMARY KEY,
    set_at INTEGER NOT NULL
) STRICT;

CREATE TABLE plans_week_targets (
    week TEXT NOT NULL REFERENCES plans_weeks(week),
    position INTEGER NOT NULL,
    target TEXT NOT NULL CHECK (json_type(target) = 'object'),
    PRIMARY KEY (week, position)
) STRICT;

CREATE TABLE plans_tasks (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    day TEXT NOT NULL,
    title TEXT NOT NULL,
    short_label TEXT,
    goal_id INTEGER REFERENCES plans_goals(id),
    roadmap_item_id INTEGER REFERENCES plans_roadmap_items(id),
    time TEXT,
    duration INTEGER,
    notes TEXT NOT NULL,
    units INTEGER NOT NULL CHECK (units BETWEEN 1 AND 10000),
    done_at INTEGER,
    skipped INTEGER NOT NULL DEFAULT 0 CHECK (skipped IN (0, 1)),
    moved_from_day TEXT,
    position INTEGER NOT NULL,
    CHECK (NOT (skipped AND done_at IS NOT NULL))
) STRICT;
CREATE INDEX plans_tasks_day ON plans_tasks(day, position, id);
CREATE INDEX plans_tasks_goal_day ON plans_tasks(goal_id, day, position, id);

CREATE TABLE plans_week_placements (
    task_id INTEGER PRIMARY KEY REFERENCES plans_tasks(id) ON DELETE CASCADE,
    week TEXT NOT NULL,
    target_position INTEGER NOT NULL,
    FOREIGN KEY (week, target_position) REFERENCES plans_week_targets(week, position) ON DELETE CASCADE
) STRICT;
CREATE INDEX plans_placements_week ON plans_week_placements(week, target_position);

CREATE TABLE plans_task_moves (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    task_id INTEGER NOT NULL REFERENCES plans_tasks(id) ON DELETE CASCADE,
    from_day TEXT NOT NULL,
    to_day TEXT NOT NULL,
    moved_at INTEGER NOT NULL
) STRICT;
CREATE INDEX plans_moves_task ON plans_task_moves(task_id, id);

CREATE TABLE plans_rituals (
    kind TEXT NOT NULL CHECK (kind IN ('evening', 'week-checkin', 'week-review', 'month-review', 'phase-end')),
    period TEXT NOT NULL,
    answers TEXT NOT NULL CHECK (json_type(answers) = 'object'),
    choice TEXT,
    note TEXT,
    updated_at INTEGER NOT NULL,
    completed_at INTEGER,
    PRIMARY KEY (kind, period)
) STRICT;
