import { useId, useState } from 'react';
import { useNavigate } from 'react-router';
import {
  firstGoalsMax, firstPhaseLengths, goalInputFromPreset, goalPresets, missingGoalPresets, toggleGoalArea,
  useCreatePlansGoal, usePlansGoals, type GoalPreset,
} from '@erid/core';
import { Alert } from '../../ui/parts';
import { ArrowLeft, CheckIcon, Chevron, Dot } from './parts';

/**
 * FirstGoals, step 1 of 3 of first run. Step 2 is Rocky's setup
 * (FirstCompanion), which waits for step 5; Continue goes on to the phase.
 */
export function FirstGoalsScreen() {
  const navigate = useNavigate();
  const create = useCreatePlansGoal();
  const goals = usePlansGoals();
  const [picked, setPicked] = useState<GoalPreset['key'][]>([]);
  const [weeks, setWeeks] = useState<number>(8);
  const [failed, setFailed] = useState(false);
  const ids = { areas: useId(), len: useId() };
  const go = async () => {
    if (!picked.length || create.isPending) return;
    setFailed(false);
    // Skip a preset whose goal is already there, so a retry never duplicates one.
    const presets = missingGoalPresets(picked, goals.data ?? []);
    try {
      for (const [i, preset] of presets.entries()) await create.mutateAsync(goalInputFromPreset(preset, i));
    } catch {
      setFailed(true);
      return;
    }
    const phase = `/rituals/phase/new?weeks=${weeks}`;
    navigate(picked.includes('custom') ? `/plans/goals/new?next=${encodeURIComponent(phase)}` : phase, { replace: true });
  };
  return (
    <main className="j-screen p-screen">
      <div className="j-scroll">
        <div className="p-first">
          <header className="p-first-bar steps">
            <button type="button" className="j-icon press" aria-label="Back" onClick={() => navigate('/')}><ArrowLeft /></button>
            <div role="img" aria-label="Step 1 of 3" className="steps-bar"><span className="on" /><span /><span /></div>
            <span className="mono steps-count">1 of 3</span>
          </header>
          <h1 className="p-title"><strong>What are you</strong> working on?</h1>
          <p className="p-sub">Pick one to three. You can change them any time.</p>
          <div className="p-first-head"><span id={ids.areas} className="label">Goal areas</span><span className="mono p-num">{picked.length} / {firstGoalsMax}</span></div>
          <div role="group" aria-labelledby={ids.areas} className="p-areas">
            {goalPresets.map((p) => {
              const on = picked.includes(p.key);
              return (
                <button key={p.key} type="button" role="checkbox" aria-checked={on} className={`p-area press${on ? ' on' : ''}`}
                  onClick={() => setPicked((s) => toggleGoalArea(s, p.key))}>
                  <Dot colour={p.key === 'custom' ? undefined : p.colour} hollow={p.key === 'custom'} />
                  <span className="p-grow"><span className="p-area-name">{p.name}</span><span className="p-area-meta">{p.meta}</span></span>
                  <span className={`p-check${on ? ' on' : ' full'}`} aria-hidden="true">{on && <CheckIcon />}</span>
                </button>
              );
            })}
          </div>
          <div id={ids.len} className="label p-first-label">First phase length</div>
          <div role="group" aria-labelledby={ids.len} className="p-lengths">
            {firstPhaseLengths.map((w) => (
              <button key={w} type="button" aria-pressed={weeks === w} className="press" onClick={() => setWeeks(w)}>{w} weeks</button>
            ))}
          </div>
          <p className="p-note">A phase is a fixed stretch. Weeks and days inside it stay flexible.</p>
          {failed && <Alert>Couldn't save your goals. Try again.</Alert>}
        </div>
      </div>
      <div className="p-cta">
        <button type="button" className="btn btn-primary split press" disabled={!picked.length || create.isPending || goals.isPending} onClick={() => void go()}>
          <span>Continue</span><Chevron size={20} sw={1.8} />
        </button>
      </div>
    </main>
  );
}
