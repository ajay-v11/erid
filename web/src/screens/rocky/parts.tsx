// Shared pieces of the Rocky screens (AgentChat, DesktopChat, the DesktopHome
// panel). They only render and handle input; the logic is in @erid/core.

import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent, type ReactNode } from 'react';
import type { BudgetBar, ChatItem, QuickReply } from '@erid/core';
import { ArrowLeft, ChevronDown, Info, More, Send, Stop } from './icons';
import './rocky.css';

export function RockyAvatar({ small = false }: { small?: boolean }) {
  return <span className={`rc-avatar${small ? ' small' : ''}`} aria-hidden="true"><img src="/img/rocky.webp" alt="" /></span>;
}

/** Rocky standing above the conversation (the idle figure and its shadow). */
export function RockyFigure({ width = 170, off = false }: { width?: number; off?: boolean }) {
  return (
    <div className={`r-figure${off ? ' off' : ''}`} aria-hidden="true">
      <img className="rocky-idle" src="/img/rocky.webp" alt="" style={{ width }} />
      <div className="r-figure-shadow" style={{ width: Math.round(width * 0.65) }} />
    </div>
  );
}

/** Three pebbles tumbling: Rocky is thinking. */
export function Pebbles() {
  return <span className="pebs" aria-hidden="true"><i /><i /><i /></span>;
}

export function RockyHeader({ title, subtitle, onBack, onSubtitle, onOptions, backLabel = 'Chats', context }: {
  title: string; subtitle: string; onBack?: () => void; onSubtitle?: () => void; onOptions?: () => void; backLabel?: string;
  /** The context bar: the header's bottom hairline filling up, gold past 80%. */
  context?: number;
}) {
  return (
    <header className="r-head">
      {context !== undefined && <span className={`r-head-bar${context >= 80 ? ' gold' : ''}`} style={{ width: `${context}%` }} aria-hidden="true" />}
      <div className="r-head-left">
        {onBack && <button type="button" className="r-icon press" aria-label={backLabel} onClick={onBack}><ArrowLeft /></button>}
        {onSubtitle ? (
          <button type="button" className="r-head-title press" aria-label="Mode and model" onClick={onSubtitle}>
            <span className="r-head-name">{title}</span>
            <span className="r-head-sub">{subtitle}<ChevronDown /></span>
          </button>
        ) : (
          <span className="r-head-title">
            <span className="r-head-name">{title}</span>
            <span className="r-head-sub">{subtitle}</span>
          </span>
        )}
      </div>
      {onOptions && <button type="button" className="r-icon press" aria-label="Chat options" onClick={onOptions}><More /></button>}
    </header>
  );
}

export function BudgetBanner({ bar, onOk }: { bar: BudgetBar; onOk: () => void }) {
  return (
    <div className={`r-budget ${bar.kind}`} role="status">
      <span className="r-budget-icon"><Info /></span>
      <span className="r-budget-text">{bar.text}</span>
      {bar.kind === 'warn' && <button type="button" className="r-budget-ok press" onClick={onOk}>OK</button>}
    </div>
  );
}

/**
 * The conversation rows. Cards (proposals, receipts) come from renderCard by
 * proposal id; under lets a reply carry a button (keyed by item key).
 */
export function ChatLog({ items, bubbles = false, renderCard, under }: {
  items: ChatItem[]; bubbles?: boolean;
  renderCard?: (proposalId: number) => ReactNode;
  under?: Record<string, ReactNode>;
}) {
  return (
    <>
      {items.map((item) => {
        switch (item.kind) {
          case 'day':
            return <div key={item.key} className="label r-day">{item.label}</div>;
          case 'user':
            return <div key={item.key} className={`r-me${item.pending ? ' pending' : ''}`}>{item.text}</div>;
          case 'rocky':
            return (
              <div key={item.key} className="r-rocky">
                {!bubbles && <div className="r-who"><RockyAvatar /><span className="label">Rocky</span></div>}
                <p className="r-text">{item.text}</p>
                {item.meta && (
                  <div className="mono r-meta">
                    {[item.meta.cost, item.meta.model].filter(Boolean).join(' · ')}
                    {item.meta.note && <span className="r-meta-note">{item.meta.cost || item.meta.model ? ' · ' : ''}{item.meta.note}</span>}
                  </div>
                )}
                {under?.[item.key]}
              </div>
            );
          case 'card': {
            const card = renderCard?.(item.proposalId);
            return card ? <div key={item.key} className="r-card-slot">{card}</div> : null;
          }
          case 'mark':
            return <ModeDivider key={item.key} text={item.text} />;
          case 'live':
            return (
              <div key={item.key} className="r-rocky" aria-busy="true">
                {!bubbles && <div className="r-who"><RockyAvatar /><span className="label">Rocky</span></div>}
                <p className="r-text">{item.text}</p>
              </div>
            );
          case 'thinking':
            return (
              <div key={item.key} className="r-rocky" aria-label="Rocky is thinking">
                {!bubbles && <div className="r-who"><RockyAvatar /><span className="label">Rocky</span></div>}
                <div className="r-thinking"><Pebbles /></div>
              </div>
            );
        }
      })}
    </>
  );
}

/** "Earlier messages summarised · View" (ChatIndicators). */
export function SummaryDivider({ onView }: { onView?: () => void }) {
  return (
    <div className="r-divider">
      <span aria-hidden="true" />
      <span>Earlier messages summarised{onView && <> · <button type="button" className="r-divider-link press" onClick={onView}>View</button></>}</span>
      <span aria-hidden="true" />
    </div>
  );
}

/** A quiet divider: "Now in Goals · 1:42 pm" (ChatModes). */
export function ModeDivider({ text }: { text: string }) {
  return <div className="r-divider"><span aria-hidden="true" /><span>{text}</span><span aria-hidden="true" /></div>;
}

export function Notice({ children }: { children: ReactNode }) {
  return <div className="r-notice"><span className="r-notice-icon"><Info /></span><span>{children}</span></div>;
}

export function QuickReplies({ replies, onPick, disabled }: { replies: QuickReply[]; onPick: (r: QuickReply) => void; disabled?: boolean }) {
  return (
    <div className="r-chips" role="group" aria-label="Quick replies">
      {replies.map((r) => (
        <button key={r.label} type="button" className="r-chip press" disabled={disabled && r.send} onClick={() => onPick(r)}>
          <span>{r.label}</span>
        </button>
      ))}
    </div>
  );
}

/**
 * The message box and send button. While Rocky replies, send becomes stop.
 * TODO(stage 4): the attach button takes the mic's old place (ChatAttach).
 */
export function Composer({ placeholder, busy, onSend, onStop, fill, inputId = 'chat-input' }: {
  placeholder: string; busy: boolean; onSend: (text: string) => Promise<boolean> | boolean; onStop: () => void;
  /** Text to put in the box (a quick reply that needs finishing). */
  fill?: { text: string; n: number };
  inputId?: string;
}) {
  const [draft, setDraft] = useState('');
  const input = useRef<HTMLTextAreaElement>(null);
  useEffect(() => {
    if (!fill) return;
    setDraft(fill.text);
    input.current?.focus();
  }, [fill]);
  // Grow with the text, up to five lines.
  useEffect(() => {
    const el = input.current;
    if (!el) return;
    el.style.height = '';
    el.style.height = `${Math.min(el.scrollHeight, 132)}px`;
  }, [draft]);
  const empty = draft.trim() === '';
  async function submit(e?: FormEvent) {
    e?.preventDefault();
    if (busy || empty) return;
    const text = draft;
    setDraft('');
    const ok = await onSend(text);
    if (!ok) setDraft((d) => d || text);
  }
  function key(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault();
      void submit();
    }
  }
  return (
    <form className="r-compose" onSubmit={submit}>
      <div className="r-field">
        <label htmlFor={inputId} className="sr-only">Message Rocky</label>
        <textarea id={inputId} ref={input} rows={1} value={draft} placeholder={placeholder} autoComplete="off"
          onChange={(e) => setDraft(e.target.value)} onKeyDown={key} />
      </div>
      {busy ? (
        <button type="button" className="r-send stop press" aria-label="Stop the reply" onClick={onStop}><Stop /></button>
      ) : (
        <button type="submit" className="r-send press" aria-label="Send message" aria-disabled={empty || undefined}><Send /></button>
      )}
    </form>
  );
}

/** A bottom sheet over a scrim (ChatSettings, ChatOptions, ChatActions). */
export function Sheet({ label, onClose, children }: { label: string; onClose: () => void; children: ReactNode }) {
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const el = dialog.current;
    el?.showModal();
    // Focus the sheet itself, not its first button, so nothing shows a
    // focus ring until the keyboard moves.
    el?.focus();
    return () => el?.close();
  }, []);
  return (
    <dialog ref={dialog} className="r-sheet" aria-label={label} tabIndex={-1}
      onCancel={(e) => { e.preventDefault(); onClose(); }}
      onClick={(e) => { if (e.target === e.currentTarget) onClose(); }}>
      <div className="r-sheet-body">
        <div className="r-grip" aria-hidden="true" />
        {children}
      </div>
    </dialog>
  );
}
