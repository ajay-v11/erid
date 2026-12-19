import { useState, type ReactNode } from 'react';
import { Link, Navigate } from 'react-router';
import { isApiError, phaseMainGoal, plansOverview, useCancelPlansPhase, usePlansToday, type TargetRow } from '@erid/core';
import { Alert } from '../../ui/parts';
import { Mark } from '../../ui/icons';
import { Bar, Chevron, Dot, GoalTile, Hero, LockIcon, Pending, PlansNav, PlusIcon, colourStyle } from './parts';

function SerifHead({ title, sub }: { title: [string, string]; sub: ReactNode }) {
  return (
    <div className="p-head">
      <h2 className="p-h2"><strong>{title[0]}</strong> {title[1]}</h2>
      <div className="p-head-sub">{sub}</div>
    </div>
  );
}

function TargetLine({ row, marker }: { row: TargetRow; marker?: number }) {
  return (
    <li className="p-target">
      <div className="p-target-top">
        <span className="p-target-name"><span className="p-dot" style={colourStyle(row.colour)} aria-hidden="true" />{row.label}</span>
        <span className="mono p-num">{row.achieved} of {row.count}{marker !== undefined ? ` · ${row.percent}%` : ''}</span>
      </div>
      {row.segments ? (
        <span className="p-segs" style={colourStyle(row.colour)} aria-hidden="true">
          {row.segments.map((on, i) => <span key={i} className={on ? 'on' : undefined} />)}
        </span>
      ) : (
        <span className="p-marked">
          <Bar percent={row.percent} colour={row.colour} />
          {marker !== undefined && <span className="p-marker" style={{ left: `${marker}%` }} aria-hidden="true" />}
        </span>
      )}
    </li>
  );
}

/** A phase before its first day can still change or be cancelled; cancelling asks for a second tap. */
function WaitingPhase({ id, changeTo }: { id: number; changeTo: string }) {
  const cancel = useCancelPlansPhase();
  const [armed, setArmed] = useState(false);
  const error = cancel.error && (isApiError(cancel.error) && cancel.error.status < 500
    ? cancel.error.message : 'Couldn’t cancel the phase. Try again.');
  return (
    <div className="p-hero-row p-hero-edit">
      <div className="p-hero-edit-actions">
        <Link to={changeTo} className="p-hero-text press">Change</Link>
        <button type="button" className="p-hero-text press" aria-pressed={armed} disabled={cancel.isPending}
          onClick={() => armed ? cancel.mutate(id) : setArmed(true)}>{armed ? 'Yes, cancel it' : 'Cancel phase'}</button>
        {armed && !cancel.isPending && <button type="button" className="p-hero-text press" onClick={() => setArmed(false)}>Keep it</button>}
      </div>
      <div className="p-hero-meta" aria-live="polite">{cancel.isPending ? 'Cancelling…'
        : armed ? 'Its targets go too. Weeks and months stay.' : 'You can change it until it starts.'}</div>
      {error && <Alert>{error}</Alert>}
    </div>
  );
}

export function PlansScreen() {
  const query = usePlansToday();
  const data = query.data;
  if (data && data.goals.filter((g) => !g.archived).length === 0) return <Navigate to="/welcome/goals" replace />;
  const view = data && plansOverview(data);
  // The phase's icon comes from the goal holding most of its targets; a neutral spark otherwise.
  const phaseGoal = data ? phaseMainGoal(data.phase, data.goals) : undefined;
  const phaseIcon = phaseGoal?.icon ?? 'spark';
  return (
    <main className="j-screen p-screen">
      <div className="j-scroll">
        <div className="p-page">
          <header className="p-bar">
            <div className="p-brand"><Mark /><span>Plans</span></div>
            <Link to="/plans/goals/new" className="j-icon p-bar-end press" aria-label="New goal"><PlusIcon /></Link>
          </header>
          <h1 className="p-title"><strong>Your</strong> plans</h1>
          {view && <p className="p-sub">{view.subtitle}</p>}
          {!view ? <div className="p-gap"><Pending error={query.isError} label="your plans" retry={() => void query.refetch()} /></div> : <>
            <Hero label={view.hero.phase ? `Phase: ${view.hero.phase.name}, overall progress` : 'This month, overall progress'}
              texture="green" badge={view.hero.badge} big={`${view.hero.percent}%`} caption={view.hero.caption} line={view.hero.line}>
              {view.hero.phase && (
                <div className="p-hero-row">
                  <GoalTile icon={phaseIcon} colour={phaseGoal?.colour} />
                  <div className="p-grow">
                    <div className="p-hero-name">{view.hero.phase.name}</div>
                    <div className="mono p-hero-range">{view.hero.phase.range}</div>
                  </div>
                  {!view.hero.phase.changeTo && <span className="p-muted" role="img" aria-label="Phase is fixed"><LockIcon /></span>}
                </div>
              )}
              {view.hero.phase?.changeTo && <WaitingPhase id={view.hero.phase.id} changeTo={view.hero.phase.changeTo} />}
              {view.hero.action && (
                <Link to={view.hero.action.to} className="p-hero-row p-hero-action press">
                  <div className="p-grow">
                    <div className="p-hero-name">{view.hero.action.label}</div>
                    <div className="p-hero-meta">{view.hero.action.meta}</div>
                  </div>
                  <span className="p-muted"><Chevron size={20} /></span>
                </Link>
              )}
            </Hero>

            <SerifHead title={view.goals.title} sub={view.goals.sub} />
            <section className="p-panel p-goal-list" aria-label={view.goals.title.join(' ')}>
              {view.goals.rows.map((row) => (
                <Link key={row.key} to={`/plans/goals/${row.goalId}`} className="p-goal-row">
                  <span className="p-goal-top">
                    <Dot colour={row.colour} />
                    <span className="p-goal-name">{row.name}</span>
                    <span className="mono p-num">{row.value}</span>
                    <span className="p-muted"><Chevron size={16} /></span>
                  </span>
                  {row.meta && <span className="p-goal-meta">{row.meta}</span>}
                  <Bar percent={row.percent} colour={row.colour} />
                </Link>
              ))}
            </section>

            <SerifHead title={view.month.title} sub={view.month.sub} />
            <section className="p-panel p-pad" aria-label={`Month: ${view.month.title[0]}`}>
              {view.month.rows.length ? <>
                <ul className="p-targets">{view.month.rows.map((row) => <TargetLine key={row.key} row={row} marker={view.month.clock} />)}</ul>
                <p className="p-note">The marker shows where the month's clock is: {view.month.clock}%.</p>
              </> : <>
                <p className="p-empty">No goals for {view.month.title[0]} yet.</p>
                {view.month.setTo && <Link className="p-link" to={view.month.setTo}>Set {view.month.title[0]} goals<Chevron size={16} sw={1.8} /></Link>}
              </>}
            </section>

            <SerifHead title={view.week.title} sub={<><span className="mono">{view.week.range}</span> · {view.week.sub}</>} />
            <section className="p-panel p-pad" aria-label={view.week.title.join(' ')}>
              {view.week.rows.length
                ? <ul className="p-targets">{view.week.rows.map((row) => <TargetLine key={row.key} row={row} />)}</ul>
                : <p className="p-empty">No targets this week yet.</p>}
              <Link className="p-link" to={view.week.planTo}>{view.week.rows.length ? 'See the week on days' : 'Plan the week'}<Chevron size={16} sw={1.8} /></Link>
            </section>
          </>}
        </div>
      </div>
      <PlansNav />
    </main>
  );
}
