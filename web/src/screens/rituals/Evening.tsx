import { useEffect, useRef, useState, type DragEvent, type FormEvent, type ReactNode } from 'react';
import { Link, useNavigate } from 'react-router';
import {
  arrangeTomorrow, bestWeekdayLabel, doneOfLabel, formatDayShort, formatTaskTime, moveTomorrowRow,
  moveTomorrowRowBefore, openReviewTasks, plannedThings, quickTomorrow, scorePercent, sortTomorrowRows, storedChoices,
  storedTaskIds, tomorrowRows, toggleChoice, useApplyTomorrow, useDay, usePlansToday, useReviewEvening, useRitualAction,
  useSaveEveningNote, useUndoTomorrow, weekdayIndex, weekdayNames,
  type Choices, type Goal, type Ritual, type Schemas, type TomorrowRow,
} from '@erid/core';
import { Close, Mark, Plus } from '../../ui/icons';
import { Alert } from '../../ui/parts';
import { MoodDial } from '../journal/Ritual';
import { CheckCircle, Frame, GoalDot, Grip, Header, Heading, Hero, Pending, Primary } from './parts';

const planPath = '/rituals/evening/plan';

function Steps({ step }: { step: number }) {
  return <div className="ritual-steps" aria-hidden="true">
    {[1, 2, 3].map((i) => <span className={i <= step ? 'on' : ''} key={i} />)}
  </div>;
}

export function EveningReview() {
  const today = usePlansToday();
  if (!today.data) return <Pending label="today" error={today.isError} retry={() => void today.refetch()} />;
  if (today.data.evening?.answers.reviewSaved || today.data.evening?.completed_at) {
    return <ResumePlan />;
  }
  return <ReviewJournal key={today.data.day.day} today={today.data} />;
}

function ResumePlan() {
  const navigate = useNavigate();
  useEffect(() => { void navigate(planPath, { replace: true }); }, [navigate]);
  return null;
}

function ReviewJournal({ today }: { today: Schemas['PlansToday'] }) {
  const journal = useDay(today.day.day);
  if (!journal.data) return <Pending label="today’s journal" error={journal.isError} retry={() => void journal.refetch()} />;
  return <ReviewForm today={today} journal={journal.data} />;
}

function ReviewForm({ today, journal }: { today: Schemas['PlansToday']; journal: Schemas['JournalDay'] }) {
  const day = today.day.day;
  const [choices, setChoices] = useState<Choices>(() => storedChoices(today.evening));
  const [step, setStep] = useState(1);
  const [ritual, setRitual] = useState(today.evening);
  const [mood, setMood] = useState(journal.mood?.value ?? 2);
  const [note, setNote] = useState(today.evening?.note ?? '');
  const heading = useRef<HTMLDivElement>(null);
  const review = useReviewEvening(day);
  const saveNote = useSaveEveningNote(day);
  const action = useRitualAction();
  const navigate = useNavigate();
  useEffect(() => { heading.current?.querySelector('h1')?.focus(); }, [step]);
  const done = today.day.tasks.filter((task) => task.done_at || choices[task.id] === 'done');
  const open = openReviewTasks(today.day.tasks, choices);
  const tally = scorePercent({ committed: today.day.score.committed, achieved: done.length });

  function proceed() {
    void action.run(async () => {
      if (step === 1) {
        setRitual(await review.mutateAsync(choices));
        setStep(2);
      } else if (ritual) {
        await saveNote.mutateAsync({ ritual, mood, note });
        void navigate(planPath, { replace: true });
      }
    });
  }

  return <Frame className={step === 1 ? 'ritual-evening ritual-arrival' : 'ritual-evening'} action={<>
    {action.error && <Alert>{action.error}</Alert>}
    <Primary next busy={action.busy} onClick={proceed}>{step === 1 ? 'Continue to mood' : 'Continue'}</Primary>
  </>}>
    <Header close to="/" meta={`${step} of 3`} busy={action.busy} />
    <Steps step={step} />
    <div ref={heading} key={step}>
      {step === 1 && <>
        <Heading lead="A steady" rest={`${weekdayNames[weekdayIndex(day)]}.`}>{formatDayShort(day)} · here’s the day, as it happened.</Heading>
        <Hero label="Today in numbers" chip={doneOfLabel(done.length, today.day.score.committed)} score={tally}
          unit="of today" caption={today.day.best_weekday_this_month ? bestWeekdayLabel(day)
            : tally === null ? 'Nothing was committed for today.' : undefined}>
          {done.length > 0 && <ul className="ritual-done-list">
            {done.map((task) => <li key={task.id}>
              <CheckCircle checked /><span>{task.title}</span>
              {task.goal_id && <GoalDot goal={today.goals.find(({ id }) => id === task.goal_id)} />}
              <span className="mono">{task.time ? formatTaskTime(task.time) : '—'}</span>
            </li>)}
          </ul>}
        </Hero>
        {open.length > 0 && <section className="ritual-open" aria-label="Not yet today">
          <h2 className="label">Not yet</h2>
          {open.map((task) => {
            const goal = today.goals.find(({ id }) => id === task.goal_id);
            return <div className="panel ritual-open-card" key={task.id}>
              <div className="ritual-task-row">
                <button type="button" className="ritual-icon ritual-task-check" aria-label={`Done: ${task.title}`}
                  aria-pressed={choices[task.id] === 'done'} disabled={action.busy}
                  onClick={() => setChoices(toggleChoice(choices, task.id, 'done'))}>
                  <CheckCircle checked={choices[task.id] === 'done'} />
                </button>
                <div><strong>{task.title}</strong>
                  <div className="ritual-meta"><GoalDot goal={goal} /> {goal?.name ?? 'Untagged'}
                    {task.time && <> · planned for <span className="mono">{formatTaskTime(task.time)}</span></>}
                  </div>
                </div>
              </div>
              <div className="ritual-pair" role="group" aria-label={`What to do with ${task.title}`}>
                <button type="button" className="ritual-button ritual-outline press" aria-pressed={choices[task.id] === 'carry'}
                  disabled={action.busy} onClick={() => setChoices(toggleChoice(choices, task.id, 'carry'))}>Carry to tomorrow</button>
                <button type="button" className="ritual-button ritual-outline press" aria-pressed={choices[task.id] === 'let-go'}
                  disabled={action.busy} onClick={() => setChoices(toggleChoice(choices, task.id, 'let-go'))}>Let it go</button>
              </div>
            </div>;
          })}
        </section>}
      </>}
      {step === 2 && <>
        <Heading lead="How are you," rest="really?">Tap a mark on the dial.</Heading>
        <MoodDial value={mood} onChange={setMood} />
        <section className="panel j-mood-note ritual-note">
          <div className="j-section-head"><label htmlFor="ritual-note">Anything on your mind?</label><span className="label">Optional</span></div>
          <textarea id="ritual-note" value={note} disabled={action.busy} maxLength={500}
            onChange={(event) => setNote(event.target.value)} placeholder="A line is plenty." />
          <p className="ritual-meta">Saved on today’s journal page.</p>
        </section>
      </>}
    </div>
  </Frame>;
}

export function EveningPlan() {
  const today = usePlansToday();
  if (!today.data) return <Pending label="tomorrow" error={today.isError} retry={() => void today.refetch()} />;
  return <TomorrowForm key={today.data.day.day} today={today.data} />;
}

function TomorrowForm({ today }: { today: Schemas['PlansToday'] }) {
  const day = today.day.day;
  const tomorrow = today.tomorrow.day;
  const [ritual, setRitual] = useState<Ritual | undefined>(today.evening);
  const [rows, setRows] = useState<TomorrowRow[]>(() => sortTomorrowRows(tomorrowRows(today, storedChoices(today.evening), [])));
  const [omitted, setOmitted] = useState<string[]>([]);
  const [tweak, setTweak] = useState(false);
  const [dragging, setDragging] = useState<string>();
  const [input, setInput] = useState('');
  const [parseError, setParseError] = useState('');
  const nextKey = useRef(0);
  const apply = useApplyTomorrow(day, tomorrow);
  const undo = useUndoTomorrow(day, tomorrow);
  const action = useRitualAction();
  const visible = rows.filter((row) => !omitted.includes(row.key));

  function arrange(order: string[]) {
    setRows((current) => arrangeTomorrow(current, order, {}, []));
  }

  function nudge(key: string, offset: -1 | 1) {
    arrange(moveTomorrowRow(visible, key, offset));
  }

  function drop(key: string, before: string) {
    if (key === before) return;
    arrange([...moveTomorrowRowBefore(visible, key, before), ...omitted]);
  }

  function remove(row: TomorrowRow) {
    if (row.id && !(row.carried && row.task.day === day)) return;
    if (row.id) setOmitted([...omitted, row.key]);
    else setRows(rows.filter((item) => item.key !== row.key));
  }

  const removable = (row: TomorrowRow) => !row.id || (row.carried && row.task.day === day);

  function add(event: FormEvent) {
    event.preventDefault();
    const parsed = quickTomorrow(input, day, tomorrow, today.timezone, today.goals);
    if (!parsed.task) { setParseError(parsed.error); return; }
    nextKey.current += 1;
    setRows(sortTomorrowRows([...rows, { key: `new-${nextKey.current}`, task: parsed.task }]));
    setParseError('');
    setInput('');
  }

  if (ritual?.completed_at) {
    const first = visible[0];
    const undoPlan = () => void action.run(async () => {
      const result = await undo.mutateAsync({
        ritual, carried: storedTaskIds(ritual, 'carried'), added: storedTaskIds(ritual, 'added'),
      });
      setRitual(result);
      setRows(sortTomorrowRows(tomorrowRows(today, storedChoices(result), [])));
      setOmitted([]);
    });
    return <Frame className="ritual-evening ritual-saved" action={<>
      {action.error && <Alert>{action.error}</Alert>}
      <div className="ritual-pair">
        <button type="button" className="ritual-button ritual-outline press" disabled={action.busy} onClick={undoPlan}>Undo</button>
        <Primary to="/">Good night</Primary>
      </div>
    </>}>
      <div className="ritual-saved-copy" role="status">
        <CheckCircle checked large />
        <Heading lead="Tomorrow’s set." rest="Sleep well." />
        <p className="ritual-sub">{visible.length ? <>{plannedThings(visible.length)}, first up {first?.task.title}{first?.task.time && <> at <span className="mono">{formatTaskTime(first.task.time)}</span></>}.</> : 'Nothing on the list.'}</p>
      </div>
      <span className="ritual-goodnight-mark" aria-hidden="true"><Mark /></span>
    </Frame>;
  }

  return <Frame className="ritual-evening ritual-tomorrow" action={<>
    {action.error && <Alert>{action.error}</Alert>}
    <div className="ritual-pair">
      <button type="button" className="ritual-button ritual-outline press" aria-pressed={tweak} disabled={action.busy}
        onClick={() => setTweak(!tweak)}>Tweak</button>
      <Primary next busy={action.busy} disabled={!!input.trim()} onClick={() => void action.run(async () => {
        const applied = visible;
        setRitual(await apply.mutateAsync({ ritual, rows: applied }));
        setRows(applied);
        setOmitted([]);
      })}>Apply plan</Primary>
    </div>
  </>}>
    <Header close to="/" meta="3 of 3" />
    <Steps step={3} />
    <Heading lead="Here’s" rest="tomorrow.">{formatDayShort(tomorrow)} · drafted from today.</Heading>
    <section className="panel ritual-plan-list" aria-label="Tomorrow’s tasks">
      {visible.length ? <ul>{visible.map((row) => {
        const removeButton = tweak && removable(row)
          ? <button type="button" className="ritual-icon" aria-label={`Remove from plan: ${row.task.title}`}
            onClick={() => remove(row)} disabled={action.busy}><Close size={16} /></button>
          : undefined;
        return <PlanRow key={row.key} row={row} goals={today.goals} tweak={tweak} dragging={dragging === row.key}
          onDragStart={() => setDragging(row.key)} onDragEnd={() => setDragging(undefined)}
          onDragOver={(event) => { if (dragging) { event.preventDefault(); event.dataTransfer.dropEffect = 'move'; } }}
          onDrop={(event) => { event.preventDefault(); if (dragging) drop(dragging, row.key); setDragging(undefined); }}
          onNudge={(offset) => nudge(row.key, offset)} action={removeButton} />;
      })}</ul> : <p className="ritual-sub">A clear day. Add something if you’d like.</p>}
      {tweak && omitted.length > 0 && <div className="ritual-omitted">{rows.filter((row) => omitted.includes(row.key)).map((row) =>
        <button type="button" className="ritual-inline" key={row.key} disabled={action.busy}
          onClick={() => setOmitted(omitted.filter((key) => key !== row.key))}>Carry {row.task.title}</button>)}</div>}
    </section>
    <form className="ritual-quick" onSubmit={add}>
      <label htmlFor="ritual-quick-add" className="label">Quick add</label>
      <div className="ritual-pair">
        <input id="ritual-quick-add" className="ritual-field" value={input} maxLength={500}
          onChange={(event) => { setInput(event.target.value); setParseError(''); }} placeholder="Read 20 pages at 9:30p" disabled={action.busy} />
        <button type="submit" className="ritual-button ritual-outline" aria-label="Add to tomorrow" disabled={!input.trim() || action.busy}><Plus /></button>
      </div>
      {parseError && <Alert>{parseError}</Alert>}
    </form>
    <p className="ritual-meta">{tweak ? 'Drag to reorder, or remove what no longer fits.' : 'Drag to reorder. Nothing changes until you tap Apply.'}</p>
    {!ritual?.answers.reviewSaved && <Link className="ritual-inline" to="/rituals/evening">Review today first</Link>}
  </Frame>;
}

function PlanRow({ row, goals, tweak, dragging, action, onDragStart, onDragEnd, onDragOver, onDrop, onNudge }: {
  row: TomorrowRow; goals: Goal[]; tweak: boolean; dragging: boolean; action?: ReactNode;
  onDragStart: () => void; onDragEnd: () => void; onDragOver: (event: DragEvent) => void;
  onDrop: (event: DragEvent) => void; onNudge: (offset: -1 | 1) => void;
}) {
  const goal = goals.find(({ id }) => id === row.task.goal_id);
  return <li className={`ritual-task-row ritual-plan-row${dragging ? ' dragging' : ''}`} draggable
    onDragStart={(event) => { event.dataTransfer.effectAllowed = 'move'; onDragStart(); }}
    onDragEnd={onDragEnd} onDragOver={onDragOver} onDrop={onDrop}>
    <button type="button" className="ritual-grip" aria-label={`Reorder ${row.task.title}`}
      onKeyDown={(event) => {
        if (event.key === 'ArrowUp') { event.preventDefault(); onNudge(-1); }
        if (event.key === 'ArrowDown') { event.preventDefault(); onNudge(1); }
      }}>
      <Grip ink={tweak} />
    </button>
    <div><strong>{row.task.title}</strong><div className="ritual-meta"><GoalDot goal={goal} /> {goal?.name ?? 'Untagged'}{row.carried && ' · carried from today'}</div></div>
    {row.task.time && <span className="mono ritual-time">{formatTaskTime(row.task.time)}</span>}
    {action}
  </li>;
}
