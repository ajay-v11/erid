import { useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router';
import {
  daysBetween, formatJournalDate, goalResults, nextMonthKey, countWord, usePlansGoals, usePlansMonth,
  usePlansToday, useRitualAction, useSavePlansRitual, useSetPlansMonth, weekRange, monthSetSections, monthTargets,
  openRoadmapSections,
  type Goal, type Schemas,
} from '@erid/core';
import { ChevronRight } from '../../ui/icons';
import { Alert } from '../../ui/parts';
import { Bar, Calendar, Frame, GoalDot, Header, Heading, Hero, Lock, Pending, Primary, Stepper } from './parts';

type Month = Schemas['PlansMonth'];
const monthName = (day: string) => formatJournalDate(day, { month: 'long' });

export function MonthReview() {
  const { month = '' } = useParams();
  const data = usePlansMonth(month);
  const goals = usePlansGoals();
  if (!data.data || !goals.data) return <Pending label="the month review" error={data.isError || goals.isError}
    retry={() => { void data.refetch(); void goals.refetch(); }} />;
  return <MonthReviewForm month={data.data} goals={goals.data} />;
}

function MonthReviewForm({ month, goals }: { month: Month; goals: Goal[] }) {
  const save = useSavePlansRitual('month-review', month.month);
  const action = useRitualAction();
  const navigate = useNavigate();
  const today = usePlansToday();
  const name = monthName(month.start);
  const next = nextMonthKey(month.end);
  const groups = goalResults(month.targets, goals);
  const closed = !!today.data && today.data.day.day > month.end;
  return <Frame className="ritual-month-review" action={<>
    {action.error && <Alert>{action.error}</Alert>}
    <Primary busy={action.busy} onClick={() => void action.run(async () => {
      if (!month.review?.completed_at) await save.mutateAsync({ answers: { score: month.score } });
      void navigate(`/rituals/month-set/${next}`);
    })}>On to {monthName(`${next}-01`)}<ChevronRight size={18} /></Primary>
  </>}>
    <Header title="Month review" meta={formatJournalDate(month.start, { month: 'short', year: 'numeric' })} />
    <Heading lead={`${name},`} rest="in full" />
    <Hero label={`${name} overall result`} chip={`${name} · ${closed ? 'closed' : 'in progress'}`}
      score={month.score.committed ? month.score.percent : null}
      unit="overall" caption={groups.length ? `Of what you committed to, across ${countWord(groups.length)} ${groups.length === 1 ? 'goal' : 'goals'}` : 'No targets were set.'}>
      <div className="ritual-hero-strip"><span className="ritual-tile"><Calendar /></span>
        <div><strong>{weekRange(month.start, month.end)}</strong><p className="ritual-meta">{groups.length} {groups.length === 1 ? 'goal' : 'goals'}</p></div>
      </div>
    </Hero>
    {groups.length > 0 && <section className="panel ritual-results" aria-label="Goal results">
      <ul>{groups.map((result) => <li className="ritual-result-lined" key={result.id}>
        <div className="ritual-result-row"><GoalDot goal={result.goal} />
          <strong>{result.goal?.name ?? result.rows[0]?.target.title}</strong>
          <span className="mono ritual-meta">{result.achieved} / {result.committed}{result.unit ? ` ${result.unit}` : ''}</span>
          <span className="mono ritual-percent">{result.percent}%</span></div>
        <p className="ritual-result-note">{result.detail}</p>
        <Bar percent={result.percent} goal={result.goal} />
      </li>)}</ul>
    </section>}
  </Frame>;
}

export function MonthSet() {
  const { month = '' } = useParams();
  const data = usePlansMonth(month);
  const goals = usePlansGoals();
  if (!data.data || !goals.data) return <Pending label="the month" error={data.isError || goals.isError}
    retry={() => { void data.refetch(); void goals.refetch(); }} />;
  return <MonthSetForm key={month} month={data.data} goals={goals.data} />;
}

function MonthSetForm({ month, goals }: { month: Month; goals: Goal[] }) {
  const [counts, setCounts] = useState<Record<number, number>>({});
  const [roadmap, setRoadmap] = useState<number[]>([]);
  const save = useSetPlansMonth(month.month);
  const action = useRitualAction();
  const locked = !!month.set_at;
  const name = monthName(month.start);
  const active = goals.filter((goal) => !goal.archived);
  const { chips, steppers } = monthSetSections(goals);
  const days = daysBetween(month.start, month.end) + 1;
  const targets = monthTargets(goals, counts, roadmap);
  const chosen = new Set(targets.map(({ goal_id }) => goal_id)).size;
  return <Frame className="ritual-month-set" action={<>
    {action.error && <Alert>{action.error}</Alert>}
    {locked ? <Primary to="/plans">Done</Primary> : <Primary busy={action.busy} disabled={targets.length === 0 || targets.length > 100}
      onClick={() => void action.run(async () => { await save.mutateAsync({ targets }); })}><Lock /> Lock {name}</Primary>}
  </>}>
    <Header title={`Set ${name}`} meta={weekRange(month.start, month.end)} />
    <Heading lead="What is" rest={`${name} for?`}>{locked ? `${chosen} ${chosen === 1 ? 'goal' : 'goals'}, set once. The weeks inside stay flexible.`
      : `${active.length} ${active.length === 1 ? 'goal' : 'goals'}, chosen once. They lock once set.`}</Heading>
    {locked ? <section className="panel ritual-results" aria-label="Locked month targets">
      <ul>{month.targets.map(({ target }, index) => <li className="ritual-target-row" key={index}>
        <GoalDot goal={goals.find(({ id }) => id === target.goal_id)} /><strong>{target.title}</strong>
        <span className="mono">{target.count}{target.unit ? ` ${target.unit}` : ''}</span>
      </li>)}</ul>
      {!month.targets.length && <p className="ritual-sub">No targets were set.</p>}
    </section> : <>
      {chips.map((goal) => {
        const sections = openRoadmapSections(goal);
        return <section className="panel ritual-month-roadmap" aria-label={`${goal.name} sections`} key={goal.id}>
          <div className="ritual-result-row"><GoalDot goal={goal} /><strong>{goal.name} sections</strong></div>
          <p className="ritual-meta ritual-roadmap-note">Next on your roadmap.</p>
          <div className="ritual-chips" role="group" aria-label={`${goal.name} sections for ${name}`}>
            {sections.map((item) => <button className="ritual-chip press" type="button" key={item.id} disabled={action.busy}
              aria-pressed={roadmap.includes(item.id)}
              onClick={() => setRoadmap(roadmap.includes(item.id) ? roadmap.filter((id) => id !== item.id) : [...roadmap, item.id])}>{item.title}</button>)}
          </div>
        </section>;
      })}
      {steppers.length > 0 && <section className="panel ritual-results" aria-label="Work counts">
        <ul>{steppers.map((goal) => {
          const count = counts[goal.id] ?? 0;
          return <li key={goal.id} className="ritual-target-row">
            <GoalDot goal={goal} />
            <div><strong>{goal.name}</strong><p className="ritual-meta">{count
              ? `About ${Math.round(count / days * 7 * 10) / 10} a week` : 'Task units this month'}</p></div>
            <Stepper title={goal.name} value={count} disabled={action.busy}
              change={(next) => setCounts({ ...counts, [goal.id]: next })} />
          </li>;
        })}</ul>
      </section>}
      {!active.length && <p className="ritual-sub"><Link to="/plans/goals/new">Add a goal</Link> to choose monthly targets.</p>}
    </>}
    <section className={`panel ritual-lock-note${locked ? ' locked' : ''}`} aria-label="About locking">
      <div><Lock /><strong>{locked ? `${name} is set` : 'Locks once set'}</strong></div>
      <p className="ritual-meta">{locked ? `Goals and the end date stay as they are. The weeks inside are yours to rearrange.`
        : `Once you set ${name}, its goals and end date stay as they are, so the result is honest. Weeks and days inside remain flexible.`}</p>
    </section>
  </Frame>;
}
