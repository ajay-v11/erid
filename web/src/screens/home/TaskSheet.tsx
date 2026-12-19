// TaskSheet: a task's time, goal, notes and history; done, move or skip.

import { useEffect, useRef, useState } from 'react';
import {
  taskInputFrom, taskSheetView, useMovePlansTask, usePlansTask, usePlansToday, useSetPlansTaskDone,
  useSetPlansTaskSkipped, useUpdatePlansTask, type Schemas,
} from '@erid/core';
import { Close, Mark } from '../../ui/icons';
import { Alert } from '../../ui/parts';
import { Flights, boxOf, useFlights } from './PaperPlane';
import { CheckGlyph } from './icons';

export function TaskSheet({ id, onClose }: { id: number; onClose: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const saveAndClose = useRef(onClose);
  const task = usePlansTask(id);
  const today = usePlansToday();
  useEffect(() => {
    const el = dialog.current;
    el?.showModal();
    return () => el?.close();
  }, []);
  const ready = task.data && today.data;
  return (
    <dialog ref={dialog} className="h-sheet" aria-label={task.data ? `Task: ${task.data.title}` : 'Task'}
      onCancel={(e) => { e.preventDefault(); saveAndClose.current(); }}
      onClick={(e) => {
        if (e.target !== e.currentTarget) return;
        const box = e.currentTarget.getBoundingClientRect();
        if (e.clientY < box.top || e.clientX < box.left || e.clientX > box.right) saveAndClose.current();
      }}>
      <div className="h-grip" aria-hidden="true" />
      {ready ? <TaskBody task={task.data} today={today.data} onClose={onClose} closeAction={saveAndClose} /> : (
        <>
          <div className="h-sheet-head"><span /><button type="button" className="h-icon h-close" aria-label="Close" onClick={onClose}><Close /></button></div>
          {task.isError || today.isError
            ? <Alert>Couldn't load this task. <button type="button" className="h-text-button" onClick={() => { void task.refetch(); void today.refetch(); }}>Try again</button></Alert>
            : <p className="h-sheet-pending pulse" role="status">Loading the task…</p>}
        </>
      )}
    </dialog>
  );
}

function TaskBody({ task, today, onClose, closeAction }: {
  task: Schemas['PlansTask']; today: Schemas['PlansToday']; onClose: () => void; closeAction: { current: () => void };
}) {
  const view = taskSheetView(task, today.goals, today.day.day);
  const done = useSetPlansTaskDone();
  const move = useMovePlansTask();
  const skip = useSetPlansTaskSkipped();
  const update = useUpdatePlansTask(task.id);
  const [notes, setNotes] = useState(task.notes);
  const [picked, setPicked] = useState<{ day: string; label: string; set: boolean }>();
  // Saves are chained, never dropped: the next one starts from the last input.
  const queue = useRef<Promise<void>>(Promise.resolve());
  const latest = useRef<Schemas['PlansTaskInput']>(taskInputFrom(task));
  const titleBlock = useRef<HTMLDivElement>(null);
  const { flights, launch } = useFlights();
  const error = done.isError || move.isError || skip.isError || update.isError;
  const busy = done.isPending || move.isPending || skip.isPending || update.isPending;
  const goals = today.goals.filter((goal) => !goal.archived || goal.id === task.goal_id);

  function toggleDone() {
    if (!view.done && titleBlock.current) {
      const box = boxOf(titleBlock.current);
      launch('sheet', { ...box, left: box.left - 12, width: box.width + 24 }, <>
        <span className="h-ghost-title">{view.title}</span>
        <span className="h-ghost-date">{view.dateLine}</span>
      </>);
    }
    done.mutate({ id: task.id, done: !view.done });
  }

  async function pick(option: { day: string; label: string }) {
    if (picked?.day === option.day && !picked.set) {
      try {
        await move.mutateAsync({ id: task.id, day: option.day });
        setPicked({ ...option, set: true });
      } catch { /* keep the choice available to retry */ }
    } else {
      setPicked({ ...option, set: false });
    }
  }

  function save(change: Partial<Schemas['PlansTaskInput']>, drop: (keyof Schemas['PlansTaskInput'])[] = []) {
    const input = { ...latest.current, ...change };
    for (const key of drop) delete input[key];
    latest.current = input;
    const request = queue.current.then(() => update.mutateAsync(input)).then(() => {});
    queue.current = request.catch(() => {});
    return request;
  }

  // A move or a skip changes other fields; keep the chained input in step.
  useEffect(() => { latest.current = taskInputFrom(task); }, [task]);

  useEffect(() => {
    closeAction.current = () => {
      const request = notes !== latest.current.notes ? save({ notes }) : queue.current;
      void request.then(onClose, () => {});
    };
    return () => { closeAction.current = onClose; };
  });

  const goalValue = task.goal_id ? String(task.goal_id) : '';
  return (
    <>
      <div className="h-sheet-head">
        {view.badge ? <span className="h-badge"><Mark size={16} />{view.badge}</span> : <span />}
        <button type="button" className="h-icon h-close" aria-label="Close" onClick={() => closeAction.current()}><Close /></button>
      </div>
      <div ref={titleBlock} className="h-sheet-title-block">
        <h2 className={`h-sheet-title${view.done ? ' done' : ''}`}>{view.title}</h2>
        <div className="h-sheet-date">{view.dateLine}</div>
      </div>

      <div className="h-tiles">
        <label className="h-tile-field">
          <span className="label">Time</span>
          <span className="mono h-tile-value">{view.time}</span>
          <input type="time" aria-label={`Time: ${view.time}. Tap to change`} value={task.time ?? ''} disabled={busy}
            onChange={(e) => void (e.target.value ? save({ time: e.target.value }) : save({}, ['time'])).catch(() => {})} />
        </label>
        <label className="h-tile-field">
          <span className="label">Goal</span>
          <span className="h-tile-value h-tile-goal">
            {view.tint && <span className="h-dot" style={{ '--c': view.tint.dark, '--cl': view.tint.light } as React.CSSProperties} />}
            {view.goal}
          </span>
          <select aria-label={`Goal: ${view.goal}. Tap to change`} value={goalValue} disabled={busy}
            onChange={(e) => void (e.target.value ? save({ goal_id: Number(e.target.value) }, ['roadmap_item_id']) : save({}, ['goal_id', 'roadmap_item_id'])).catch(() => {})}>
            <option value="">Untagged</option>
            {goals.map((goal) => <option key={goal.id} value={goal.id}>{goal.name}</option>)}
          </select>
        </label>
      </div>

      <div className="h-sheet-section">
        <label htmlFor="task-notes" className="label">Notes</label>
        <textarea id="task-notes" className="h-notes" rows={2} value={notes} placeholder="Add a note" maxLength={8000}
          onChange={(e) => setNotes(e.target.value)}
          onBlur={() => { if (notes !== task.notes) void save({ notes }).catch(() => {}); }} />
      </div>

      {view.history.length > 0 && (
        <div className="h-sheet-section">
          <div className="label">History</div>
          <ul className="h-history">
            {view.history.map((h, i) => (
              <li key={i} className={h.current ? 'current' : ''}>
                <span className="h-history-dot" aria-hidden="true" />
                <span>{h.text}<span className="mono">{h.mono}</span></span>
              </li>
            ))}
          </ul>
        </div>
      )}

      <button type="button" className="btn btn-primary center press h-done" aria-pressed={view.done} disabled={busy} onClick={toggleDone}>
        <CheckGlyph size={20} width={2} />{view.done ? 'Done. Nicely done' : 'Done'}
      </button>

      <div className="h-sheet-section">
        <div className="label">Move to</div>
        <div className="h-moves">
          {view.moves.map((option) => {
            const on = picked?.day === option.day;
            return (
              <button key={option.day} type="button" aria-pressed={on} disabled={busy} onClick={() => void pick(option)}>
                <span>{on && picked.set ? `${option.label} · set` : option.label}</span>
              </button>
            );
          })}
          {picked?.set && !view.moves.some((o) => o.day === picked.day) && (
            <button type="button" aria-pressed="true" disabled><span>{picked.label} · set</span></button>
          )}
        </div>
        <div className="h-move-hint" aria-live="polite">
          {picked ? (picked.set ? `Moved to ${picked.label}. Nothing else changes.` : 'Tap again to confirm.') : 'Pick a day to move this task.'}
        </div>
      </div>

      <button type="button" className="h-skip press" aria-pressed={view.skipped} disabled={busy} onClick={() => skip.mutate({ id: task.id, skipped: !view.skipped })}>
        <span>{view.skipped ? 'Skipped for this week' : 'Skip this week'}</span>
        <small>{view.skipped ? 'It stays on this day, marked skipped. Tap to undo' : 'It stays on this day, marked skipped'}</small>
      </button>

      {error && <Alert>Couldn't save that change. Check the connection and try again.</Alert>}
      <Flights flights={flights} />
    </>
  );
}
