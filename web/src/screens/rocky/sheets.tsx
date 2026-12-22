// The chat sheets: ChatSettings (mode), ChatOptions (⋯) and ChatActions
// (rename and trash), plus the Trash list. They render props and report taps.

import { useState, type FormEvent, type ReactNode } from 'react';
import { modeLines, type RockyMode, type TrashItem } from '@erid/core';
import { Lines, NewChat, Pencil, Trash } from './icons';
import { Sheet } from './parts';

export function ChatSettingsSheet({ mode, onMode, onClose }: { mode: RockyMode; onMode: (mode: RockyMode) => void; onClose: () => void }) {
  return (
    <Sheet label="Mode and model" onClose={onClose}>
      <div className="label">This chat</div>
      <div className="r-seg" role="group" aria-label="Mode">
        {(['goals', 'general'] as const).map((m) => (
          <button key={m} type="button" className="press" aria-pressed={mode === m} onClick={() => onMode(m)}>
            {m === 'goals' ? 'Goals' : 'General'}
          </button>
        ))}
      </div>
      <p className="r-sheet-line">{modeLines[mode]}</p>
      {/* TODO(stage 4): the model list (one per chat, ₹ tiers) goes here. */}
    </Sheet>
  );
}

function Row({ icon, label, end, onClick, sub }: { icon: ReactNode; label: string; end?: string; onClick?: () => void; sub?: string }) {
  const body = <>
    <span className="r-list-icon">{icon}</span>
    <span className="r-list-main"><span className="r-list-title">{label}</span>{sub && <span className="r-list-sub">{sub}</span>}</span>
    {end && <span className="mono r-list-end">{end}</span>}
  </>;
  return <li>{onClick ? <button type="button" className="r-list-row press" onClick={onClick}>{body}</button> : <div className="r-list-row">{body}</div>}</li>;
}

export type OptionsContext = { used: string; of: string; percent: number; mark: number };

export function ChatOptionsSheet(props: {
  onClose: () => void;
  context?: OptionsContext;
  chatCost?: string;
  month?: { spent: string; of?: string };
  summary?: { label: string; onOpen?: () => void };
  onNew: () => void;
  onRename?: () => void;
  onTrash?: () => void;
}) {
  const { context } = props;
  return (
    <Sheet label="Chat options" onClose={props.onClose}>
      {context && (
        <>
          <div className="r-sheet-row"><span className="label">Context</span><span className="mono r-small">{context.used} of {context.of}</span></div>
          <div className="r-context" aria-hidden="true">
            <div style={{ width: `${context.percent}%` }} />
            <span style={{ left: `${context.mark}%` }} />
          </div>
          <p className="r-sheet-note">At the gold mark, older messages are summarised. Nothing is deleted.</p>
        </>
      )}
      {(props.chatCost || props.month) && (
        <div className={`r-costs${context ? '' : ' first'}`}>
          {props.chatCost && <div><strong>{props.chatCost}</strong><span>this chat</span></div>}
          {props.month && <div><strong>{props.month.spent}</strong><span>{props.month.of ? `of ${props.month.of} this month` : 'this month'}</span></div>}
        </div>
      )}
      <ul className="r-list">
        {props.summary && <Row icon={<Lines />} label="Summary of earlier messages" end={props.summary.label} onClick={props.summary.onOpen} />}
        <Row icon={<NewChat size={20} />} label="New chat" onClick={props.onNew} />
        {props.onRename && <Row icon={<Pencil />} label="Rename" onClick={props.onRename} />}
        {props.onTrash && <Row icon={<Trash size={20} />} label="Move to trash" onClick={props.onTrash} />}
      </ul>
    </Sheet>
  );
}

export function ChatActionsSheet({ name, onSave, onTrash, onClose }: {
  name: string; onSave: (name: string) => void; onTrash: () => void; onClose: () => void;
}) {
  const [value, setValue] = useState(name);
  function save(e: FormEvent) {
    e.preventDefault();
    if (value.trim()) onSave(value.trim());
  }
  return (
    <Sheet label="This chat" onClose={onClose}>
      <div className="label">This chat</div>
      <form onSubmit={save}>
        <label htmlFor="chat-name" className="r-name-label">Name</label>
        <div className="r-name">
          <input id="chat-name" type="text" value={value} onChange={(e) => setValue(e.target.value)} maxLength={120} />
          <button type="submit" className="r-save press">Save</button>
        </div>
      </form>
      <p className="r-sheet-note">Rocky names a chat after its first few messages. Yours stays.</p>
      <ul className="r-list r-list-gap">
        <Row icon={<Trash size={18} />} label="Move to trash" sub="Kept 30 days, then deleted for good" onClick={onTrash} />
      </ul>
    </Sheet>
  );
}

export type { TrashItem };

export function TrashList({ items, confirming, onRestore, onDelete, onConfirm, onKeep, onEmpty }: {
  items: TrashItem[]; confirming?: number;
  onRestore: (id: number) => void; onDelete: (id: number) => void; onConfirm: (id: number) => void; onKeep: () => void; onEmpty: () => void;
}) {
  // Emptying deletes for good too, so it asks once like Delete forever.
  const [emptying, setEmptying] = useState(false);
  return (
    <>
      <div className="label r-trash-count">{items.length === 1 ? '1 chat' : `${items.length} chats`}</div>
      <ul className="r-trash">
        {items.map((c) => (
          <li key={c.id}>
            <div className="r-trash-head">
              <span className="r-list-main"><span className="r-list-title">{c.title}</span><span className="r-list-sub">{c.meta}</span></span>
              <span className="mono r-list-end">{c.left}</span>
            </div>
            {confirming === c.id && (
              <p className="r-trash-confirm">Delete it for good? The chat and the photos only it used are gone. This can't be undone.</p>
            )}
            <div className="r-trash-buttons">
              {confirming === c.id ? <>
                <button type="button" className="rc-btn primary press" onClick={() => onConfirm(c.id)}>Yes, delete it</button>
                <button type="button" className="rc-btn press" onClick={onKeep}>Keep it</button>
              </> : <>
                <button type="button" className="rc-btn primary press" onClick={() => onRestore(c.id)}>Restore</button>
                <button type="button" className="rc-btn press" onClick={() => onDelete(c.id)}>Delete forever</button>
              </>}
            </div>
          </li>
        ))}
      </ul>
      {items.length > 0 && (emptying ? (
        <div className="r-empty-confirm">
          <p className="r-trash-confirm">Delete everything here for good? This can't be undone.</p>
          <div className="r-trash-buttons">
            <button type="button" className="rc-btn primary press" onClick={() => { setEmptying(false); onEmpty(); }}>Yes, delete all</button>
            <button type="button" className="rc-btn press" onClick={() => setEmptying(false)}>Keep them</button>
          </div>
        </div>
      ) : <button type="button" className="r-empty-trash press" onClick={() => setEmptying(true)}>Empty trash</button>)}
    </>
  );
}
