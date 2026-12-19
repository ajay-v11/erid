import { useId, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router';
import {
  goalColourLabels, goalColourNames, goalIconLabels, goalIcons, goalNameError, useCreatePlansGoal, usePlansGoals,
  type GoalColour, type GoalIcon,
} from '@erid/core';
import { Alert } from '../../ui/parts';
import { ArrowLeft, Chevron, Dot, GoalGlyph } from './parts';

/** New goal: no board of its own, so it follows FirstGoals (rows, chips, bottom bar). */
export function NewGoalScreen() {
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const goals = usePlansGoals();
  const create = useCreatePlansGoal();
  const [name, setName] = useState('');
  const [colour, setColour] = useState<GoalColour>('dsa');
  const [icon, setIcon] = useState<GoalIcon>('graph');
  const [touched, setTouched] = useState(false);
  const ids = { name: useId(), colour: useId(), icon: useId() };
  const error = goalNameError(name);
  const next = params.get('next');
  const submit = () => {
    setTouched(true);
    if (error) return;
    const order = goals.data?.length ?? 0;
    create.mutate({ name: name.trim(), colour, icon, order, archived: false }, {
      onSuccess: (goal) => navigate(next && next.startsWith('/') ? next : `/plans/goals/${goal.id}`, { replace: true }),
    });
  };
  return (
    <main className="j-screen p-screen">
      <div className="j-scroll">
        <form className="p-first" id="new-goal" onSubmit={(e) => { e.preventDefault(); submit(); }}>
          <header className="p-first-bar">
            <button type="button" className="j-icon press" aria-label="Back" onClick={() => navigate(-1)}><ArrowLeft /></button>
          </header>
          <h1 className="p-title"><strong>A new</strong> goal</h1>
          <p className="p-sub">Name it, give it a colour. A roadmap comes next.</p>

          <label className="label p-first-label" htmlFor={ids.name}>Name</label>
          <div className={`field p-name${touched && error ? ' bad' : ''}`}>
            <input id={ids.name} type="text" value={name} maxLength={120} autoComplete="off" placeholder="Like DSA prep or Fitness"
              onChange={(e) => setName(e.target.value)} aria-invalid={touched && !!error} />
          </div>
          {touched && error && <p className="p-field-error" role="alert">{error}</p>}

          <div id={ids.colour} className="label p-first-label">Colour</div>
          <div role="radiogroup" aria-labelledby={ids.colour} className="p-chips">
            {goalColourNames.map((c) => (
              <button key={c} type="button" role="radio" aria-checked={colour === c} className="p-chip press" onClick={() => setColour(c)}>
                <Dot colour={c} />{goalColourLabels[c]}
              </button>
            ))}
          </div>

          <div id={ids.icon} className="label p-first-label">Icon</div>
          <div role="radiogroup" aria-labelledby={ids.icon} className="p-chips">
            {goalIcons.map((i) => (
              <button key={i} type="button" role="radio" aria-checked={icon === i} aria-label={goalIconLabels[i]} className="p-chip icon press" onClick={() => setIcon(i)}>
                <GoalGlyph icon={i} size={20} />
              </button>
            ))}
          </div>
          <p className="p-note">The dumbbell makes it a sessions goal: a weekly count and a split. Anything else works through a roadmap.</p>
          {create.isError && <Alert>Couldn't create the goal. Try again.</Alert>}
        </form>
      </div>
      <div className="p-cta">
        <button type="submit" form="new-goal" className="btn btn-primary split press" disabled={create.isPending}>
          <span>{create.isPending ? 'Creating…' : 'Create goal'}</span><Chevron size={20} sw={1.8} />
        </button>
      </div>
    </main>
  );
}
