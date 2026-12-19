import { useEffect, useRef, useState, type CSSProperties, type FormEvent } from 'react';
import {
  quickAddAdjustment, quickAddView, useCreatePlansTask, type QuickAddAdjust, type QuickAddChip, type Schemas,
} from '@erid/core';
import { Close } from '../../ui/icons';
import { Alert } from '../../ui/parts';
import { CalendarGlyph, CheckGlyph, ClockGlyph, HashGlyph } from './icons';
import { Flights, boxOf, useFlights } from './PaperPlane';

const suggestions = ['Pull day thursday evening', 'Read 20 pages tonight', 'Call Mom tomorrow 6pm'];

function ChipIcon({ chip }: { chip: QuickAddChip }) {
  switch (chip.kind) {
    case 'day': return <CalendarGlyph size={14} />;
    case 'time': return <ClockGlyph size={14} />;
    case 'count': return <HashGlyph size={14} />;
    case 'goal': return (
      <span className="h-dot" style={{ '--c': chip.tint?.dark, '--cl': chip.tint?.light } as CSSProperties} aria-hidden="true" />
    );
  }
}

export function QuickAddSheet({ data, now, onClose }: { data: Schemas['PlansToday']; now: Date; onClose: () => void }) {
  const [text, setText] = useState('');
  const [adjust, setAdjust] = useState<QuickAddAdjust>({});
  const dialog = useRef<HTMLDialogElement>(null);
  const inputBox = useRef<HTMLDivElement>(null);
  const closeTimer = useRef<number | undefined>(undefined);
  const add = useCreatePlansTask();
  const { flights, launch } = useFlights();
  const context = { goals: data.goals, timezone: data.timezone, today: data.day.day };
  const view = quickAddView(text, context, now, adjust);
  const locked = add.isPending || add.isSuccess;

  useEffect(() => {
    const el = dialog.current;
    el?.showModal();
    return () => {
      el?.close();
      clearTimeout(closeTimer.current);
    };
  }, []);

  function changeText(value: string) {
    setText(value);
    setAdjust({});
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    if (!view.input || locked) return;
    add.mutate(view.input, { onSuccess: () => {
      if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
        onClose();
        return;
      }
      if (inputBox.current) launch('input', boxOf(inputBox.current), text);
      closeTimer.current = window.setTimeout(onClose, 2000);
    } });
  }

  return (
    <dialog ref={dialog} className="h-sheet h-quick" aria-label="Quick add"
      onCancel={(event) => { event.preventDefault(); if (!add.isPending) onClose(); }}
      onClick={(event) => {
        if (!add.isPending && event.target === event.currentTarget
          && event.clientY < event.currentTarget.getBoundingClientRect().top) onClose();
      }}>
      <div className="h-grip" aria-hidden="true" />
      <form onSubmit={submit}>
        <div className="h-sheet-head">
          <div>
            <div className="label">Quick add</div>
            <h2 className="h-card-title"><strong>Say it</strong> the way you'd say it.</h2>
          </div>
          <button type="button" className="h-icon h-close" aria-label="Close" disabled={add.isPending} onClick={onClose}><Close /></button>
        </div>
        <div className="h-quick-input" ref={inputBox}>
          <label className="sr-only" htmlFor="quick-add-text">Quick add a task</label>
          <input id="quick-add-text" value={text} placeholder="e.g. dijkstra tomorrow morning, 2 problems"
            readOnly={locked} onChange={(event) => changeText(event.target.value)} />
        </div>
        {view.title && <div className="h-understood">
          <div className="h-understood-label"><span className="label">Understood as</span><span>tap to adjust</span></div>
          <div className="h-card-title"><strong>{view.title}</strong></div>
          <div className="h-chips">
            {view.chips.map((chip, i) => (
              <button type="button" key={chip.kind} className="h-chip press" aria-label={chip.aria} disabled={locked}
                style={{ animationDelay: `${90 * i}ms` }}
                onClick={() => setAdjust({ ...adjust, ...quickAddAdjustment(chip.kind, view, context) })}>
                <span className={chip.kind === 'time' || chip.kind === 'count' ? 'mono' : undefined}><ChipIcon chip={chip} />{chip.label}</span>
              </button>
            ))}
          </div>
        </div>}
        <div className="h-suggestions" aria-label="Suggestions">
          {suggestions.map((suggestion) => (
            <button type="button" key={suggestion} className="h-chip press" disabled={locked} onClick={() => changeText(suggestion)}>
              <span>{suggestion}</span>
            </button>
          ))}
        </div>
        {add.isError && <Alert>Couldn't add that task. Check the connection and try again.</Alert>}
        <button className="btn btn-primary center press h-add-submit" disabled={!view.input || locked}>
          {add.isSuccess ? <><CheckGlyph size={18} width={2} />{view.action.replace(/^Add /, 'Added ')}</> : add.isPending ? 'Adding…' : view.action}
        </button>
      </form>
      <Flights flights={flights} />
    </dialog>
  );
}
