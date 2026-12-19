import type { ReactNode } from 'react';
import { useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router';
import {
  foldTitles, formatTaskTime, goalFlavour, goalUnitNoun, roadmapDetail, roadmapOutline, sectionToComplete, sessionMeta,
  sessionSplitIcon, sessionsDetail, sessionsRange, useCreatePlansTask, useDeletePlansTask, usePlansGoal,
  usePlansGoalActivity, usePlansToday, useSetPlansRoadmapDone, useSetPlansTaskDone, type Schemas,
} from '@erid/core';
import { Alert } from '../../ui/parts';
import {
  ArrowDown, ArrowLeft, ArrowUp, Bar, Chevron, Dot, GoalTile, Hero, LegsIcon, Pencil, Pending, PlusIcon, Tick, CheckIcon, colourStyle,
} from './parts';

type Goal = Schemas['PlansGoal'];
type Today = Schemas['PlansToday'];
type Item = Schemas['PlansRoadmapItem'];
type Task = Schemas['PlansTask'];

export function GoalScreen() {
  const id = Number(useParams().id);
  const goal = usePlansGoal(id);
  const today = usePlansToday();
  const navigate = useNavigate();
  const flavour = goal.data && goalFlavour(goal.data);
  return (
    <main className="j-screen p-screen">
      <div className="j-scroll">
        <div className="p-detail-top">
          <header className="p-detail-bar">
            <div className="p-row-center">
              <button type="button" className="j-icon press" aria-label="Back to Plans" onClick={() => navigate('/plans')}><ArrowLeft /></button>
              <span className="p-detail-title">{goal.data?.name ?? ''}</span>
            </div>
            {goal.data && (
              <Link className="j-icon press" to={`/plans/goals/${id}/roadmap`} aria-label={flavour === 'sessions' ? 'Edit split' : 'Edit roadmap'}><Pencil /></Link>
            )}
          </header>
        </div>
        <div className="p-detail">
          {goal.data && today.data
            ? flavour === 'sessions' ? <SessionsGoal goal={goal.data} today={today.data} /> : <RoadmapGoal goal={goal.data} today={today.data} />
            : <div className="p-gap"><Pending error={goal.isError || today.isError} label="this goal" retry={() => { void goal.refetch(); void today.refetch(); }} /></div>}
        </div>
      </div>
    </main>
  );
}

function Tiles({ tiles }: { tiles: { value: string; label: string }[] }) {
  return (
    <div className="p-tiles">
      {tiles.map((t) => <div key={t.label} className="p-stat"><div className="p-stat-value">{t.value}</div><div className="p-stat-label">{t.label}</div></div>)}
    </div>
  );
}

function NextBar({ when, task }: { when?: string; task?: Task }) {
  if (!task || !when) return null;
  return (
    <div className="p-next">
      <div className="p-next-copy"><div className="label">Next session</div><div className="mono p-next-when">{when}</div></div>
      <Link className="btn btn-primary center press p-next-btn" to={`/task/${task.id}`}>Start session</Link>
    </div>
  );
}

function useTicks(goal: Goal) {
  const setItem = useSetPlansRoadmapDone();
  const setTask = useSetPlansTaskDone();
  const [error, setError] = useState<string>();
  const tickItem = (item: Item) => {
    const done = item.done_at === undefined;
    // Ticking the last topic closes its section; unticking a topic reopens a closed section.
    const parent = item.parent_id ? goal.roadmap.find((row) => row.id === item.parent_id) : undefined;
    const section = done ? sectionToComplete(goal, item.id) : parent?.done_at !== undefined ? parent?.id : undefined;
    setError(undefined);
    setItem.mutate({ id: item.id, done }, {
      onSuccess: () => {
        if (section) setItem.mutate({ id: section, done }, { onError: () => setError(`Couldn't update the section of ${item.title}. Try again.`) });
      },
      onError: () => setError(`Couldn't update ${item.title}. Try again.`),
    });
  };
  const tickTask = (task: Task) => {
    setError(undefined);
    setTask.mutate({ id: task.id, done: task.done_at === undefined }, { onError: () => setError(`Couldn't update ${task.title}. Try again.`) });
  };
  return { tickItem, tickTask, error, busy: setItem.isPending };
}

function RoadmapGoal({ goal, today }: { goal: Goal; today: Today }) {
  const view = roadmapDetail(goal, today);
  const outline = roadmapOutline(goal);
  const { tickItem, tickTask, error, busy } = useTicks(goal);
  const [open, setOpen] = useState<{ done?: boolean; topics?: boolean; upcoming?: boolean }>({});
  const create = useCreatePlansTask();
  const remove = useDeletePlansTask();
  const editTo = `/plans/goals/${goal.id}/roadmap`;
  const next = outline.next;
  const queued = next && today.tomorrow.tasks.find((t) => t.roadmap_item_id === next.id);
  const noun = (n: number) => goalUnitNoun(goal, n);
  const units = (item: Item) => item.units ? `${item.units} ${noun(item.units)}` : undefined;
  const phaseItems = new Set((today.phase?.targets ?? []).map((t) => t.target.roadmap_item_id).filter(Boolean));

  const topics = outline.current ? outline.current.open : outline.upcoming;
  const shownTopics = open.topics ? topics : topics.slice(0, outline.current ? 2 : 4);
  const restTopics = topics.slice(shownTopics.length);
  const upcoming = outline.current ? outline.upcoming : [];
  const shownUpcoming = open.upcoming ? upcoming : upcoming.slice(0, 2);
  const restUpcoming = upcoming.slice(shownUpcoming.length);
  const rows: ReactNode[] = [];

  if (outline.done.length) {
    if (open.done) {
      for (const item of outline.done) rows.push(
        <li key={`d${item.id}`} className="p-li">
          <Tick done label={`${item.title}, done`} onToggle={() => tickItem(item)} busy={busy} />
          <div className="p-li-main"><div className="p-li-copy"><div className="p-li-title dim">{item.title}</div></div></div>
        </li>,
      );
    } else {
      const n = outline.done.length;
      rows.push(
        <li key="done" className="p-li">
          <Tick done label="" />
          <button type="button" className="p-li-main p-li-button" aria-expanded={false} onClick={() => setOpen({ ...open, done: true })}>
            <div className="p-li-copy">
              <div className="p-li-title dim">{n} {outline.sectioned ? (n === 1 ? 'section' : 'sections') : ''} done</div>
              <div className="p-li-meta ellipsis">{n === 1 ? outline.done[0]!.title : `${outline.done[0]!.title} to ${outline.done[n - 1]!.title}`}</div>
            </div>
            <span className="p-muted"><Chevron /></span>
          </button>
        </li>,
      );
    }
  }
  if (outline.current) {
    const c = outline.current;
    rows.push(
      <li key="current" className="p-li tall">
        <Tick done={false} current colour={goal.colour} label={`Mark ${c.section.title} done`} onToggle={() => tickItem(c.section)} busy={busy} />
        <Link to={editTo} className="p-li-main">
          <div className="p-li-copy">
            <div className="p-li-title">{c.section.title}</div>
            <div className="p-li-meta"><span className="mono">{c.done} / {c.total}</span> {goal.icon === 'graph' ? 'topics' : 'items'} · {c.percent}%</div>
            <Bar percent={c.percent} colour={goal.colour} animate={false} />
          </div>
          <span className="p-tag">Current</span>
          <span className="p-muted"><Chevron /></span>
        </Link>
      </li>,
    );
  }
  shownTopics.forEach((item, i) => rows.push(
    <li key={`t${item.id}`} className="p-li">
      <Tick done={false} label={`Mark ${item.title} done`} onToggle={() => tickItem(item)} busy={busy} />
      <div className="p-li-main">
        <div className="p-li-copy">
          <div className="p-li-title">{item.title}</div>
          {i === 0 && <div className="p-li-meta">{queued ? `Tomorrow${queued.time ? `, ${formatTaskTime(queued.time)}` : ''}` : outline.current ? 'Next topic' : 'Next up'}</div>}
        </div>
        {units(item) && <span className="mono p-li-side">{units(item)}</span>}
        {!outline.current && phaseItems.has(item.id) && <span className="p-li-status">Phase goal</span>}
      </div>
    </li>,
  ));
  if (restTopics.length) rows.push(
    <li key="more-topics" className="p-li">
      <Tick done={false} label="" />
      <button type="button" className="p-li-main p-li-button" onClick={() => setOpen({ ...open, topics: true })}>
        <span className="p-li-title p-grow">{foldTitles(restTopics.map((t) => t.title))}</span>
        <span className="mono p-li-side">{restTopics.length} {goal.icon === 'graph' ? 'topics' : 'more'}</span>
      </button>
    </li>,
  );
  if (next) rows.push(
    <li key="queue" className="p-li">
      <span className="p-tick p-accent" aria-hidden="true">{queued ? <CheckIcon size={18} sw={1.6} /> : <PlusIcon size={18} />}</span>
      <button type="button" className="p-li-main p-li-button p-accent press" disabled={create.isPending || remove.isPending}
        onClick={() => queued
          ? remove.mutate(queued.id)
          : create.mutate({ day: today.tomorrow.day, title: next.title, goal_id: goal.id, roadmap_item_id: next.id, ...(next.units && { units: next.units }) })}>
        <span>{queued ? "On tomorrow's plan" : `Add ${next.title} to tomorrow`}</span>
        {queued && <span className="p-li-meta">Undo</span>}
      </button>
    </li>,
  );
  shownUpcoming.forEach((item) => rows.push(
    <li key={`u${item.id}`} className="p-li">
      <Tick done={false} label={`Mark ${item.title} done`} onToggle={() => tickItem(item)} busy={busy} />
      <Link to={editTo} className="p-li-main">
        <span className="p-li-title p-grow soft">{item.title}</span>
        <span className="p-li-status">{phaseItems.has(item.id) ? 'Phase goal' : 'Upcoming'}</span>
        <span className="p-muted"><Chevron /></span>
      </Link>
    </li>,
  ));
  if (restUpcoming.length) rows.push(
    <li key="more-up" className="p-li">
      <Tick done={false} label="" />
      <button type="button" className="p-li-main p-li-button" onClick={() => setOpen({ ...open, upcoming: true })}>
        <span className="p-li-title p-grow soft">{foldTitles(restUpcoming.map((t) => t.title), 1)}</span>
        <span className="p-li-status">Upcoming</span>
        <span className="p-muted"><Chevron /></span>
      </button>
    </li>,
  );

  return (
    <>
      <Hero label={`${goal.name} progress`} texture={goal.colour} badge={view.hero.badge} big={`${view.hero.percent}%`} caption={view.hero.caption} line={view.hero.line}>
        <div className="p-hero-row fixed">
          <GoalTile icon={goal.icon} />
          <div className="p-grow">
            <div className="p-hero-name">{view.focus.title}</div>
            <div className="p-hero-meta"><Dot colour={goal.colour} /><span className="p-hero-meta-text">{view.focus.meta}</span></div>
          </div>
          <span className="p-hero-bar" style={colourStyle(goal.colour)} aria-hidden="true"><span className="grow" style={{ width: `${view.focus.percent}%` }} /></span>
        </div>
      </Hero>
      <Tiles tiles={view.tiles} />
      {error && <Alert>{error}</Alert>}
      {(create.isError || remove.isError) && <Alert>Couldn't change tomorrow's plan. Try again.</Alert>}
      <span className="label p-section-label">Roadmap</span>
      {rows.length ? <ul className="p-list" aria-label="Roadmap">{rows}</ul> : (
        <div className="p-list p-list-empty">
          <p className="p-empty">No roadmap yet. Paste a list, one item per line.</p>
          <Link className="p-link" to={editTo}>Add a roadmap<Chevron size={16} sw={1.8} /></Link>
        </div>
      )}
      <span className="label p-section-label">Sessions today</span>
      <SessionList tasks={view.sessions} goal={goal} onTick={tickTask} label="Sessions today" empty="Nothing for this goal today." />
      <div className="p-next-space" />
      <NextBar {...view.next} />
    </>
  );
}

function SessionList({ tasks, goal, onTick, label, empty, dates }: {
  tasks: { task: Task; meta: string; date?: string }[] | Task[]; goal: Goal; onTick: (t: Task) => void; label: string; empty: string; dates?: boolean;
}) {
  const rows = tasks.map((entry) => ('task' in entry ? entry : { task: entry, meta: sessionMeta(entry, goal), date: undefined }));
  if (!rows.length) return <div className="p-list p-list-empty"><p className="p-empty">{empty}</p></div>;
  return (
    <ul className="p-list" aria-label={label}>
      {rows.map(({ task, meta, date }) => {
        const done = task.done_at !== undefined;
        return (
          <li key={task.id} className="p-li">
            <Tick done={done} full label={`${task.title}, ${done ? 'done' : 'not done'}`} onToggle={() => onTick(task)} />
            <Link to={`/task/${task.id}`} className="p-li-main">
              <div className="p-li-copy">
                <div className={`p-li-title${done ? ' dim' : ''}`}>{task.title}</div>
                <div className="p-li-meta"><Dot colour={goal.colour} />{meta}</div>
              </div>
              <span className="mono p-li-side">{dates ? date : task.time ? formatTaskTime(task.time) : ''}</span>
            </Link>
          </li>
        );
      })}
    </ul>
  );
}

function SessionsGoal({ goal, today }: { goal: Goal; today: Today }) {
  const range = sessionsRange(today.day.day);
  const activity = usePlansGoalActivity(goal.id, range.from, range.to);
  const { tickTask, error } = useTicks(goal);
  if (!activity.data) return <div className="p-gap"><Pending error={activity.isError} label="recent sessions" retry={() => void activity.refetch()} /></div>;
  const view = sessionsDetail(goal, today, activity.data);
  const editTo = `/plans/goals/${goal.id}/roadmap`;
  const splitIcon = (title: string) => {
    const kind = sessionSplitIcon(title);
    return kind === 'push' ? <ArrowUp /> : kind === 'pull' ? <ArrowDown /> : kind === 'legs' ? <LegsIcon /> : <Dot colour={goal.colour} />;
  };
  return (
    <>
      <Hero label={`${goal.name} this week`} texture={goal.colour} badge={view.hero.badge} big={view.hero.big} caption={view.hero.caption} line={view.hero.line}>
        <div className="p-hero-row fixed">
          <GoalTile icon={goal.icon} />
          <div className="p-grow">
            <div className="p-hero-name">{view.focus?.title ?? 'Nothing planned'}</div>
            <div className="p-hero-meta"><Dot colour={goal.colour} /><span className="p-hero-meta-text">{view.focus?.meta ?? 'Add a session from Today'}</span></div>
          </div>
          <span className="p-hero-bar" style={colourStyle(goal.colour)} aria-hidden="true"><span className="grow" style={{ width: `${view.weekPercent}%` }} /></span>
        </div>
      </Hero>
      <Tiles tiles={view.tiles} />
      {error && <Alert>{error}</Alert>}

      <span className="label p-section-label">Your split</span>
      {view.split.length ? (
        <ul className="p-list" aria-label="Your split">
          {view.split.map(({ item, next }) => (
            <li key={item.id} className="p-li">
              <span className="p-tick" aria-hidden="true" style={next ? colourStyle(goal.colour) : undefined}>
                <span className={`p-split-icon${next ? ' next' : ''}`}>{splitIcon(item.title)}</span>
              </span>
              <Link to={editTo} className="p-li-main">
                <div className="p-li-copy">
                  <div className="p-li-title">{item.title}</div>
                  {item.notes && <div className="p-li-meta">{item.notes}</div>}
                </div>
                {next && <span className="p-tag">Next</span>}
                <span className="p-muted"><Chevron /></span>
              </Link>
            </li>
          ))}
        </ul>
      ) : (
        <div className="p-list p-list-empty">
          <p className="p-empty">No split yet. One session per line, like Push, Pull, Legs.</p>
          <Link className="p-link" to={editTo}>Add your split<Chevron size={16} sw={1.8} /></Link>
        </div>
      )}

      <span className="label p-section-label">Last eight weeks</span>
      <section className="p-panel p-pad" aria-label="Sessions per week, last eight weeks" style={colourStyle(goal.colour)}>
        <div className="p-bars">
          {view.bars.map((b, i) => (
            <div key={b.week} className="p-bar-col">
              <div className="p-bar-box"><div className={`p-col${b.current ? ' current' : ''}`} style={{ height: `${Math.max(b.current ? 20 : 0, Math.round(b.height * 64))}px`, animationDelay: `${i * 60}ms` }} /></div>
              <span className="mono p-bar-count">{b.count}</span>
              <span className="mono p-bar-label">{b.label}</span>
            </div>
          ))}
        </div>
        <p className="p-note">{view.barsSummary}</p>
      </section>

      <span className="label p-section-label">Recent sessions</span>
      <SessionList tasks={view.recent} goal={goal} onTick={tickTask} label="Recent sessions" empty="No sessions in the last eight weeks." dates />
      <div className="p-next-space" />
      <NextBar {...view.next} />
    </>
  );
}
