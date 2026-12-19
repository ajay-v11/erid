import { useState, type KeyboardEvent } from 'react';
import { useNavigate, useParams } from 'react-router';
import {
  addDays, checkinMoves, countTarget, dayLetter, formatDayShort, isoWeek, countWord, isoWeekKey, openTasks, parseCivilDate,
  targetCountTotal, taskMatchesTarget, useConfirmCheckin, useOptionalRitual, usePlaceWeek, usePlansGoals, usePlansToday,
  usePlansWeek, useRitualAction, useSavePlansRitual, weekPlanDrafts, weekPlanRequest, weekRange, weekdayIndex, weekdayNames,
  type Goal, type PlacementDraft, type Ritual, type Schemas, type Target,
} from '@erid/core';
import { Check } from '../../ui/icons';
import { Alert } from '../../ui/parts';
import { Bar, Frame, GoalDot, Header, Heading, Hero, Lock, Pending, Primary, Stepper } from './parts';

type Week = Schemas['PlansWeek'];

export function WeekCheckin() {
  const today = usePlansToday();
  if (!today.data) return <Pending label="this week" error={today.isError} retry={() => void today.refetch()} />;
  return <CheckinData key={today.data.week.week} today={today.data} />;
}

function CheckinData({ today }: { today: Schemas['PlansToday'] }) {
  const ritual = useOptionalRitual('week-checkin', today.week.week);
  if (ritual.data === undefined) return <Pending label="the check-in" error={ritual.isError} retry={() => void ritual.refetch()} />;
  return <CheckinForm today={today} saved={ritual.data} />;
}

function CheckinForm({ today, saved }: { today: Schemas['PlansToday']; saved: Ritual | null }) {
  const { week, goals } = today;
  const [choice, setChoice] = useState<'weekend' | 'spill'>(saved?.choice === 'weekend' ? 'weekend' : 'spill');
  const [confirmed, setConfirmed] = useState(!!saved?.completed_at);
  const action = useRitualAction();
  const confirm = useConfirmCheckin(week.week);
  const tasks = week.days.flatMap(({ tasks }) => tasks);
  const open = openTasks(tasks).length;
  const moves = checkinMoves(tasks, week.end, today.day.day, choice);
  const reviewPath = `/rituals/week-review/${week.week}`;
  const options = [
    ['weekend', 'Use the weekend', 'Fit the rest into Saturday and Sunday. Tasks already there can stay put.'],
    ['spill', 'Spill into next week', `Keep the weekend free. The leftovers join week ${isoWeek(addDays(week.end, 1)).week}.`],
  ] as const;

  /** Arrow keys move through the radios, as a radiogroup should. */
  function pick(event: KeyboardEvent<HTMLButtonElement>) {
    const keys = ['ArrowUp', 'ArrowLeft', 'ArrowDown', 'ArrowRight', 'Home', 'End'];
    if (!keys.includes(event.key)) return;
    event.preventDefault();
    const radios = [...(event.currentTarget.closest('[role="radiogroup"]')?.querySelectorAll<HTMLButtonElement>('[role="radio"]') ?? [])];
    const from = radios.indexOf(event.currentTarget);
    const to = event.key === 'Home' ? 0 : event.key === 'End' ? radios.length - 1
      : (from + (event.key === 'ArrowUp' || event.key === 'ArrowLeft' ? -1 : 1) + radios.length) % radios.length;
    const next = radios[to];
    const option = options[to];
    if (!next || !option) return;
    next.focus();
    setChoice(option[0]);
  }
  return <Frame className="ritual-checkin" action={<>
    {action.error && <Alert>{action.error}</Alert>}
    {confirmed ? <Primary to={reviewPath}><Check /> Week review</Primary>
      : <Primary busy={action.busy} onClick={() => void action.run(async () => {
        await confirm.mutateAsync({ choice, moves });
        setConfirmed(true);
      })}>Confirm</Primary>}
    <p className="ritual-foot">{confirmed ? 'Nothing else moves. Sleep well.' : 'Nothing moves until you confirm.'}</p>
  </>}>
    <Header title={`Week ${isoWeek(week.start).week}`} to="/" meta={formatDayShort(today.day.day)} />
    <Heading lead="The week," rest="so far">{weekdayNames[weekdayIndex(today.day.day)]} evening · what is left, and where it goes.</Heading>
    <section className="panel ritual-results" aria-label="Targets so far">
      {week.targets.length ? <ul>{week.targets.map(({ target, score }, index) => {
        const goal = goals.find(({ id }) => id === target.goal_id);
        const count = score.achieved === 0 ? 'not yet' : `${score.achieved} / ${score.committed}`;
        return <li className="ritual-result-lined" key={index}>
          <div className="ritual-result-row"><GoalDot goal={goal} /><strong>{target.title}</strong>
            <span className="mono ritual-meta">{count}</span></div>
          <Bar percent={score.percent} goal={goal} />
        </li>;
      })}</ul> : <p className="ritual-sub">No targets set this week.</p>}
    </section>
    <p className="ritual-checkin-prompt">{open ? `${open} ${open === 1 ? 'task is' : 'tasks are'} still open. Weekend, or next week?`
      : 'Nothing open to move.'}</p>
    <div className="ritual-radios" role="radiogroup" aria-label="Weekend pile-up">
      {options.map(([value, label, copy], index) => {
        const checked = choice === value;
        return <button type="button" className="panel ritual-radio press" key={value} role="radio"
          aria-checked={checked} tabIndex={checked ? 0 : -1} disabled={confirmed || action.busy}
          onKeyDown={pick} onClick={() => setChoice(value)}>
          <span className="ritual-radio-row">
            <span className="ritual-radio-mark" aria-hidden="true">{checked && <span />}</span>
            <strong>{label}</strong>
          </span>
          <span className="ritual-radio-copy">{copy}</span>
        </button>;
      })}
    </div>
  </Frame>;
}

export function WeekReview() {
  const { week = '' } = useParams();
  const data = usePlansWeek(week);
  const goals = usePlansGoals();
  const ritual = useOptionalRitual('week-review', week);
  if (!data.data || !goals.data || ritual.data === undefined) {
    return <Pending label="the week review" error={data.isError || goals.isError || ritual.isError}
      retry={() => { void data.refetch(); void goals.refetch(); void ritual.refetch(); }} />;
  }
  return <WeekReviewForm key={week} week={data.data} goals={goals.data} saved={ritual.data} />;
}

function WeekReviewForm({ week, goals, saved }: { week: Week; goals: Goal[]; saved: Ritual | null }) {
  const [expanded, setExpanded] = useState<number | null>(0);
  const save = useSavePlansRitual('week-review', week.week);
  const action = useRitualAction();
  const navigate = useNavigate();
  const next = addDays(week.end, 1);
  const title = `Week ${isoWeek(week.start).week}`;
  return <Frame className="ritual-week-review" action={<>
    {action.error && <Alert>{action.error}</Alert>}
    <Primary busy={action.busy} onClick={() => void action.run(async () => {
      if (!saved?.completed_at) await save.mutateAsync({ answers: { score: week.score } });
      void navigate(`/rituals/week-plan/${isoWeekKey(next)}`);
    })}>Plan week {isoWeek(next).week}</Primary>
  </>}>
    <Header title="Week review" meta={formatDayShort(week.end)} />
    <Heading lead="A steady" rest="week" />
    <Hero label={`${title} overall progress`} chip={`${title} · Sunday`}
      score={week.score.committed ? week.score.percent : null} unit="overall"
      caption={week.targets.length ? `Average of your ${countWord(week.targets.length)} ${week.targets.length === 1 ? 'target' : 'targets'}` : 'No targets were set.'}>
      <div className="ritual-hero-strip"><span className="ritual-tile"><Check size={18} /></span>
        <div><strong>{weekRange(week.start, week.end)}</strong><p className="ritual-meta">{week.score.achieved} of {week.score.committed} done</p></div>
      </div>
    </Hero>
    {week.targets.length > 0 && <section className="panel ritual-results" aria-label="Targets, one open at a time">
      <ul>{week.targets.map(({ target, score }, index) => {
        const goal = goals.find(({ id }) => id === target.goal_id);
        return <li key={index}>
          <button type="button" className="ritual-result-row ritual-disclosure" aria-expanded={expanded === index}
            onClick={() => setExpanded(expanded === index ? null : index)}>
            <GoalDot goal={goal} /><strong>{target.title}</strong>
            <span className="mono ritual-meta">{score.achieved} / {score.committed}</span>
            <span className={`mono ritual-percent${score.achieved === 0 ? ' quiet' : ''}`}>{score.achieved === 0 ? 'not yet' : `${score.percent}%`}</span>
          </button>
          {expanded === index && <div className="ritual-result-detail">
            <Bar percent={score.percent} goal={goal} />
            <p className="ritual-meta">{target.notes || `${score.achieved} of ${score.committed}${target.unit ? ` ${target.unit}` : ''} done`}</p>
          </div>}
        </li>;
      })}</ul>
    </section>}
  </Frame>;
}

export function WeekPlan() {
  const { week = '' } = useParams();
  const data = usePlansWeek(week);
  const goals = usePlansGoals();
  if (!data.data || !goals.data) return <Pending label="the week plan" error={data.isError || goals.isError}
    retry={() => { void data.refetch(); void goals.refetch(); }} />;
  return <WeekPlanForm key={week} week={data.data} goals={goals.data} />;
}

function roadmapLabel(goal: Goal | undefined, target: Target) {
  const item = target.roadmap_item_id ? goal?.roadmap.find(({ id }) => id === target.roadmap_item_id) : undefined;
  return item ? ` · ${item.title}` : '';
}

function WeekPlanForm({ week, goals }: { week: Week; goals: Goal[] }) {
  const [targets, setTargets] = useState(() => week.targets.length ? week.targets.map(({ target }) => target)
    : goals.filter((goal) => !goal.archived).map((goal) => countTarget(goal, undefined, 0)));
  const [drafts, setDrafts] = useState<PlacementDraft[]>(week.placements);
  const [targetIndex, setTargetIndex] = useState(0);
  const [selectedDay, selectDay] = useState('');
  const [saved, setSaved] = useState(!!week.set_at);
  const [newTarget, setNewTarget] = useState('');
  const [adding, setAdding] = useState(false);
  const action = useRitualAction();
  const save = usePlaceWeek(week.week);
  const active = targets[targetIndex];
  const canPlace = !!active?.count && active?.metric !== 'roadmap_items';
  const weekTasks = week.days.flatMap(({ tasks }) => tasks);
  const available = active ? weekTasks.filter((task) => !task.done_at && !task.skipped
    && taskMatchesTarget(task, active, goals) && !drafts.some(({ task_id }) => task_id === task.id)) : [];
  const targetOptions = goals.filter((goal) => !goal.archived).flatMap((goal) => [
    countTarget(goal), ...goal.roadmap.filter((item) => !item.done_at).map((item) => countTarget(goal, item, item.weekly_target ?? 1)),
  ]).filter((option) => !targets.some((target) =>
    target.goal_id === option.goal_id && target.roadmap_item_id === option.roadmap_item_id && target.metric !== 'roadmap_items'));
  const next = () => void action.run(async () => {
    const request = weekPlanRequest(targets, drafts);
    const result = await save.mutateAsync({ targets: request.targets, drafts: request.placements });
    setDrafts(weekPlanDrafts(result.placements, request.targets, targets));
    setSaved(true);
  });
  const changeDrafts = (nextDrafts: PlacementDraft[]) => {
    setDrafts(nextDrafts);
    setSaved(false);
  };
  const filled = targets.filter(({ count }) => count > 0);
  const legend = [...new Map(filled.map((target) => [target.title, target])).values()];

  return <Frame className="ritual-week-plan" action={<>
    {action.error && <Alert>{action.error}</Alert>}
    <p className="ritual-foot">{saved ? 'Targets are set. The days stay flexible.' : 'Targets lock for the week. Which day does what stays flexible.'}</p>
    <Primary busy={action.busy} disabled={saved || filled.length > 100} onClick={next}>
      {saved ? <><Lock /> Week {isoWeek(week.start).week} locked</> : <><Lock /> Lock week {isoWeek(week.start).week}</>}
    </Primary>
  </>}>
    <Header title={`Week ${isoWeek(week.start).week}`} meta={`${targetCountTotal(targets)} targets`} />
    <Heading lead="Set the" rest="week">{weekRange(week.start, week.end)} · targets, not a timetable.</Heading>
    <section className="panel ritual-results" aria-label="Weekly targets">
      {targets.length ? <ul>{targets.map((target, index) => {
        const goal = goals.find(({ id }) => id === target.goal_id);
        const meta = `${goal?.name ?? 'Goal'}${roadmapLabel(goal, target)}`;
        return <li className="ritual-target-row" key={index}>
          <GoalDot goal={goal} />
          <button type="button" className="ritual-target-choice" aria-pressed={targetIndex === index}
            onClick={() => { setTargetIndex(index); selectDay(''); }}>
            <strong>{target.title}</strong>{meta !== target.title && <span className="ritual-meta">{meta}</span>}
          </button>
          <Stepper title={target.title} value={target.count} disabled={saved || action.busy} change={(count) => {
            setTargets(targets.map((item, i) => i === index ? { ...item, count } : item));
            setSaved(false);
          }} />
        </li>;
      })}</ul> : <p className="ritual-sub">Add a goal to set targets for the week.</p>}
    </section>
    <h2 className="label ritual-section-label">Preview of the week</h2>
    <section className="panel ritual-week-grid" aria-label="Preview of the week">
      <p>{canPlace ? <>Choose a day for <strong>{active.title}</strong>.</> : 'Choose a task target above to place it on a day.'}</p>
      <div className="ritual-days">
        {week.days.map(({ day }) => {
          const placed = drafts.filter((draft) => draft.day === day && (targets[draft.target_index]?.count ?? 0) > 0);
          const weekend = weekdayIndex(day) >= 5;
          return <button type="button" className={`ritual-day${weekend ? ' weekend' : ''}`} key={day} disabled={!canPlace || saved || action.busy}
            aria-label={`${formatDayShort(day)}, ${placed.length} placed`} aria-pressed={selectedDay === day}
            onClick={() => selectDay(selectedDay === day ? '' : day)}>
            <span className="mono">{dayLetter(day)}</span>
            <span className="mono">{parseCivilDate(day).day}</span>
            <span className="ritual-day-dots" aria-hidden="true">{Array.from({ length: 4 }, (_, i) => {
              const target = targets[placed[i]?.target_index ?? -1];
              return target ? <GoalDot key={i} goal={goals.find(({ id }) => id === target.goal_id)} /> : <i key={i} />;
            })}</span>
          </button>;
        })}
      </div>
      {legend.length > 0 && <div className="ritual-legend" aria-label="Target legend">
        {legend.map((target) => <span key={target.title}><GoalDot goal={goals.find(({ id }) => id === target.goal_id)} /> {target.title}</span>)}
      </div>}
      {selectedDay && canPlace && <div className="ritual-day-editor">
        <div className="label">{formatDayShort(selectedDay)}</div>
        {drafts.map((draft, index) => draft.day === selectedDay && (targets[draft.target_index]?.count ?? 0) > 0 &&
          <div className="ritual-placed-row" key={index}>
            <span>{draft.newTask?.title ?? weekTasks.find(({ id }) => id === draft.task_id)?.title ?? 'Task'}</span>
            <button type="button" className="ritual-inline" disabled={saved || action.busy}
              onClick={() => changeDrafts(drafts.filter((_, i) => i !== index))}>Remove placement</button>
          </div>)}
        {available.length > 0 && <select className="ritual-field" aria-label={`Place an existing task on ${formatDayShort(selectedDay)}`} value="" disabled={saved || action.busy}
          onChange={(event) => changeDrafts([...drafts, { task_id: Number(event.target.value), day: selectedDay, target_index: targetIndex }])}>
          <option value="" disabled>Place an existing task</option>
          {available.map((task) => <option key={task.id} value={task.id}>{task.title} · {formatDayShort(task.day)}</option>)}
        </select>}
        <button type="button" className="ritual-button ritual-outline" disabled={saved || action.busy}
          onClick={() => changeDrafts([...drafts, {
            day: selectedDay, target_index: targetIndex,
            newTask: { day: selectedDay, title: active.title, goal_id: active.goal_id, roadmap_item_id: active.roadmap_item_id },
          }])}>Add {active.title} to {formatDayShort(selectedDay)}</button>
      </div>}
    </section>
    {targetOptions.length > 0 && (adding ? <div className="panel ritual-target-add ritual-pair">
      <select className="ritual-field" aria-label="Choose weekly target" value={newTarget} disabled={saved || action.busy}
        onChange={(event) => setNewTarget(event.target.value)}>
        <option value="">Choose a target</option>
        {targetOptions.map((target, index) => <option key={index} value={index}>{target.title}</option>)}
      </select>
      <button type="button" className="ritual-button ritual-outline" disabled={saved || !newTarget || action.busy} onClick={() => {
        const target = targetOptions[Number(newTarget)];
        if (!target) return;
        setTargetIndex(targets.length);
        setTargets([...targets, target]);
        setNewTarget('');
        setAdding(false);
        setSaved(false);
      }}>Add</button>
    </div> : <button type="button" className="ritual-inline ritual-target-add-link" disabled={saved || action.busy}
      onClick={() => setAdding(true)}>Add another target</button>)}
  </Frame>;
}
