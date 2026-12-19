import { useRef, useState } from 'react';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router';
import {
  formatDayMonth, formatDayShort, goalSummary, isCivilDate, goalTargets, countWord, phaseDraft, phaseEnd, phaseFormTargets, phaseWeeks,
  useCreatePlansPhase, useFinishPhase, useOptionalRitual, usePlansGoals, usePlansPhase, usePlansToday, useRitualAction,
  useUpdatePlansPhase, weekRange,
  type Goal, type Ritual, type Schemas,
} from '@erid/core';
import { Alert } from '../../ui/parts';
import { CheckCircle, Frame, GoalDot, Header, Heading, Helmet, Motes, Pending, Primary, Stepper } from './parts';

export function PhaseCreate() {
  const today = usePlansToday();
  if (!today.data) return <Pending label="the new phase" error={today.isError} retry={() => void today.refetch()} />;
  if (today.data.phase) return <Frame action={<Primary to="/plans">Back to Plans</Primary>}>
    <Header title="New phase" />
    {today.data.phase.start > today.data.day.day ? <>
      <Heading lead={today.data.phase.name} rest="is set." />
      <p className="ritual-sub">It starts {formatDayShort(today.data.phase.start)} and ends {formatDayShort(today.data.phase.end)}.</p>
    </> : <>
      <Heading lead={today.data.phase.name} rest="is still open." />
      <p className="ritual-sub">It ends {formatDayShort(today.data.phase.end)}.</p>
    </>}
    {today.data.day.day >= today.data.phase.end && <Link className="ritual-inline" to={`/rituals/phase/${today.data.phase.id}/end`}>End this phase</Link>}
  </Frame>;
  return <PhaseForm today={today.data.day.day} goals={today.data.goals} />;
}

/** Phase create, prefilled, for a phase that hasn't reached its first day. */
export function PhaseChange() {
  const { id = '' } = useParams();
  const today = usePlansToday();
  if (!today.data) return <Pending label="the phase" error={today.isError} retry={() => void today.refetch()} />;
  const phase = today.data.phase;
  if (!phase || String(phase.id) !== id || phase.start <= today.data.day.day) return <Frame action={<Primary to="/plans">Back to Plans</Primary>}>
    <Header title="Change phase" />
    {phase && String(phase.id) === id ? <>
      <Heading lead={phase.name} rest="has started." />
      <p className="ritual-sub">A phase is fixed from its first day. It ends {formatDayShort(phase.end)}.</p>
    </> : <Heading lead="No phase" rest="to change." />}
  </Frame>;
  return <PhaseForm key={phase.id} today={today.data.day.day} goals={today.data.goals} original={phase} />;
}

function PhaseForm({ today, goals, original }: { today: string; goals: Goal[]; original?: Schemas['PlansPhase'] }) {
  const [params] = useSearchParams();
  const [draft] = useState(() => original && phaseDraft(original));
  const [name, setName] = useState(draft?.name ?? '');
  const [start, setStart] = useState(draft?.start ?? today);
  const picker = useRef<HTMLInputElement>(null);
  const [weeks, setWeeks] = useState(() => draft?.weeks ?? phaseWeeks(params.get('weeks')));
  const [custom, setCustom] = useState(() => ![4, 8, 12].includes(weeks));
  const [selected, setSelected] = useState<number[]>(draft?.selected ?? []);
  const create = useCreatePlansPhase();
  const update = useUpdatePlansPhase(original?.id ?? 0);
  const action = useRitualAction();
  const navigate = useNavigate();
  const end = phaseEnd(start, weeks * 7);
  const targets = phaseFormTargets(goals, selected, weeks, original);
  return <Frame className="ritual-phase-create" action={<>
    {action.error && <Alert>{action.error}</Alert>}
    <Primary busy={action.busy} disabled={!name.trim() || targets.length > 100} onClick={() => void action.run(async () => {
      const input = { name: name.trim(), start, weeks, targets };
      await (original ? update.mutateAsync(input) : create.mutateAsync(input));
      void navigate('/plans');
    })}>{original ? 'Save phase' : 'Start phase'}</Primary>
  </>}>
    <Header title={original ? 'Change phase' : 'New phase'} />
    <Heading lead="Shape a" rest="season" />
    <p className="ritual-valery" lang="fr">Le vent se lève, il faut tenter de vivre.</p>
    <p className="ritual-translation">The wind is rising. We must try to live. · Paul Valéry</p>
    <div className="ritual-phase-name"><label htmlFor="ritual-phase-name" className="label">Name</label>
      <input id="ritual-phase-name" className="ritual-field" maxLength={28} value={name} disabled={action.busy}
        placeholder="Name this season" onChange={(event) => setName(event.target.value)} />
    </div>
    <div className="ritual-phase-length">
      <span className="label">Length</span>
      <div className="ritual-chips" role="group" aria-label="Length">
        {[4, 8, 12].map((count) => <button key={count} type="button" className="ritual-chip press" disabled={action.busy}
          aria-pressed={!custom && weeks === count} onClick={() => { setCustom(false); setWeeks(count); }}>{count} weeks</button>)}
        <button type="button" className="ritual-chip press" aria-pressed={custom} disabled={action.busy} onClick={() => setCustom(true)}>Custom</button>
      </div>
      {custom && <div className="panel ritual-target-row ritual-custom-length"><strong>Weeks</strong>
        <Stepper title="weeks" min={1} max={52} value={weeks} disabled={action.busy} change={setWeeks} />
      </div>}
    </div>
    <section className="panel ritual-date-band" aria-label="Dates">
      <div className="ritual-date-start">
        <span className="label" id="ritual-phase-start-label">Starts</span>
        <button type="button" className="mono ritual-date-pick press" disabled={action.busy}
          aria-label={`Starts ${formatDayShort(start)}${start === today ? ', today' : ''}. Change the start date`}
          onClick={() => openPicker(picker.current)}>{formatDayShort(start)}</button>
        <input ref={picker} type="date" className="ritual-date-input" tabIndex={-1} aria-labelledby="ritual-phase-start-label"
          value={start} required onChange={(event) => { if (isCivilDate(event.target.value)) setStart(event.target.value); }} />
      </div>
      <div><span className="label">Ends</span><span className="mono">{formatDayShort(end)}</span></div>
      <div><span className="label">Days</span><span className="mono">{weeks * 7}</span></div>
    </section>
    <div className="ritual-goal-label"><span className="label">Goals from your roadmaps</span><span className="ritual-meta">Optional</span></div>
    <section className="panel ritual-results ritual-phase-goals" aria-label="Goals from your roadmaps">
      {goals.some((goal) => !goal.archived) ? <ul>{goals.filter((goal) => !goal.archived).map((goal) => {
        const checked = selected.includes(goal.id);
        const summary = goalSummary(goal);
        return <li key={goal.id}>
          <button type="button" role="checkbox" aria-checked={checked} className="ritual-target-row ritual-target-choice"
            disabled={action.busy} onClick={() => setSelected(checked ? selected.filter((id) => id !== goal.id) : [...selected, goal.id])}>
            <CheckCircle checked={checked} /><span className="ritual-goal-copy"><strong>{goal.name}</strong>
              <span className="ritual-meta ritual-goal-meta"><GoalDot goal={goal} /> {summary || 'No roadmap items yet'}</span></span>
          </button>
        </li>;
      })}</ul> : <p className="ritual-sub">You can start without goals.</p>}
    </section>
    <p className="ritual-phase-optional">Phases are optional. Skip it, and weeks and months still work on their own.</p>
  </Frame>;
}

/** Opens the native date picker; falls back to focusing the field where showPicker is missing. */
function openPicker(input: HTMLInputElement | null) {
  if (!input) return;
  try { input.showPicker(); } catch { input.focus(); }
}

export function PhaseEnd() {
  const { id = '' } = useParams();
  const phase = usePlansPhase(Number(id));
  const today = usePlansToday();
  const goals = usePlansGoals();
  const ritual = useOptionalRitual('phase-end', id);
  if (!phase.data || !today.data || !goals.data || ritual.data === undefined) {
    return <Pending label="the phase" error={phase.isError || today.isError || goals.isError || ritual.isError}
      retry={() => { void phase.refetch(); void today.refetch(); void goals.refetch(); void ritual.refetch(); }} />;
  }
  return <Tribute key={id} phase={phase.data} goals={goals.data} today={today.data.day.day} ritual={ritual.data} />;
}

function Tribute({ phase, goals, today, ritual }: {
  phase: Schemas['PlansPhase']; goals: Goal[]; today: string; ritual: Ritual | null;
}) {
  const [choice, setChoice] = useState<'next' | 'later' | ''>(
    ritual?.choice === 'next' || ritual?.choice === 'later' ? ritual.choice : '');
  const [note, setNote] = useState(ritual?.note ?? phase.end_note ?? '');
  const finish = useFinishPhase(phase.id);
  const action = useRitualAction();
  const canClose = today >= phase.end;
  const groups = goalTargets(phase.targets);
  const choose = (value: 'next' | 'later') => void action.run(async () => {
    await finish.mutateAsync({ choice: value, note, closed: !!phase.closed_at });
    setChoice(value);
  });
  return <Frame className="ritual-phase-end" action={<>
    {action.error && <Alert>{action.error}</Alert>}
    {!canClose ? <Primary to="/plans">Back to Plans</Primary> : choice ? <div className="ritual-tribute-choice" role="status">
      <CheckCircle checked />
      <p>{choice === 'next' ? 'Lovely. Let us shape the next one.' : 'Rest first. It will be here when you are.'}</p>
      <Primary to={choice === 'next' ? '/rituals/phase/new' : '/'}>{choice === 'next' ? 'Shape the next phase' : 'Back to Today'}</Primary>
    </div> : <>
      <Primary busy={action.busy} next onClick={() => choose('next')}>Start next phase</Primary>
      <button type="button" className="ritual-button ritual-outline ritual-later press" disabled={action.busy} onClick={() => choose('later')}>Not now</button>
    </>}
  </>}>
    <div className="ritual-tribute-art" aria-hidden="true"><div className="ritual-tribute-plate" /><div className="ritual-tribute-fade" /><Motes /></div>
    <header className="ritual-header ritual-tribute-header"><Helmet /><span className="ritual-bar-title">End of phase</span>
      <span className="mono ritual-meta">{formatDayMonth(phase.end)}</span></header>
    <section className="ritual-tribute-result" aria-label="Phase result">
      <h1 className="label">{phase.name} · {canClose ? 'phase complete' : 'in progress'}</h1>
      <div className="ritual-metal">{phase.score.committed ? `${phase.score.percent}%` : '—'}</div>
      <p>{groups.length ? `Of what you committed to, averaged across ${countWord(groups.length)} ${groups.length === 1 ? 'goal' : 'goals'}.` : 'No targets were set this phase.'}</p>
      <span className="mono">{phase.weeks} {phase.weeks === 1 ? 'week' : 'weeks'} · {weekRange(phase.start, phase.end)}</span>
    </section>
    <div className="ritual-tribute-bottom">
      {groups.length > 0 && <div className="ritual-tribute-tiles">{groups.map(({ id, rows, percent }) => {
        const goal = goals.find((item) => item.id === id);
        return <div className="panel" key={id}><div className="ritual-meta"><GoalDot goal={goal} /> {goal?.name ?? rows[0]?.target.title}</div>
          <span className="mono">{percent}%</span></div>;
      })}</div>}
      {!canClose ? <p className="ritual-sub">This phase can close on {formatDayShort(phase.end)}.</p> : !phase.closed_at &&
        <details className="ritual-tribute-note"><summary>Leave a note</summary><textarea className="ritual-field" aria-label="Phase-end note"
          maxLength={8000} value={note} disabled={action.busy} onChange={(event) => setNote(event.target.value)} /></details>}
    </div>
  </Frame>;
}
