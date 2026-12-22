// Proposal cards (ProposalsNew, ProposalStates, AgentChat's "a small idea").
// Pure rendering: the state and every action come in as props.

import type { CSSProperties } from 'react';
import { goalColourCss } from '@erid/core';
import { Info, Lock, Refresh, Tick, UndoMark } from '../icons';
import { Pebbles, RockyAvatar } from '../parts';
import type { ProposalActions, ProposalBlock, ProposalCardView, ProposalRow, ProposalState } from './cardView';
import '../../plans/parts';

type Vars = CSSProperties & Record<`--${string}`, string>;
const dot = (colour?: string): Vars => ({ '--c': colour ? goalColourCss(colour) : 'transparent' });

function Dot({ colour, size = 6 }: { colour?: string; size?: number }) {
  return <span aria-hidden="true" className={`rc-dot${size === 8 ? ' big' : ''}`} style={dot(colour)} />;
}

function valueTone(state: ProposalState, row: ProposalRow): string {
  if (row.quiet) return 'muted';
  if (state === 'applied') return 'accent';
  if (state === 'superseded' || state === 'failed' || state === 'undone') return 'muted';
  return 'ink';
}

function Rows({ rows, state, actions }: { rows: ProposalRow[]; state: ProposalState; actions: ProposalActions }) {
  const picking = state === 'tweaking' || state === 'checking';
  return (
    <div className="rc-rows">
      {rows.map((row, i) => picking && row.options ? (
        <div key={i} className="rc-pick">
          <div className="rc-pick-head">
            <Dot colour={row.colour} />
            <span className="rc-row-title">{row.title}</span>
            {row.from && <span className="mono rc-from">{row.from}</span>}
          </div>
          <div className="rc-options" role="group" aria-label={`Day for ${row.title}`}>
            {row.options.map((o) => (
              <button key={o} type="button" className="press" aria-pressed={row.picked === o} onClick={() => actions.onPick?.(i, o)}>{o}</button>
            ))}
          </div>
        </div>
      ) : (
        <div key={i} className="rc-row">
          {row.colour ? <Dot colour={row.colour} /> : <span className="rc-dot-gap" aria-hidden="true" />}
          <span className="rc-row-title">{row.title}</span>
          {row.value && <span className={`mono rc-value ${valueTone(state, row)}`}>{row.value}</span>}
        </div>
      ))}
    </div>
  );
}

function Block({ block, state, actions }: { block: ProposalBlock; state: ProposalState; actions: ProposalActions }) {
  switch (block.type) {
    case 'rows':
      return <Rows rows={block.rows} state={state} actions={actions} />;
    case 'goal':
      return (
        <div className="rc-box">
          <div className="rc-goal-head">
            <Dot colour={block.colour} size={8} />
            <span className="rc-goal-name">{block.name}</span>
            {block.by && <span className="mono rc-small">{block.by}</span>}
          </div>
          {block.meta && <div className="rc-goal-meta">{block.meta}</div>}
          <ol className="rc-steps">
            {block.steps.map((s, i) => (
              <li key={i}>
                <span className="mono rc-small rc-step-n">{String(i + 1).padStart(2, '0')}</span>
                <span className="rc-step-title">{s.title}</span>
                {s.when && <span className="mono rc-small">{s.when}</span>}
              </li>
            ))}
          </ol>
        </div>
      );
    case 'phase':
      return (
        <div className="rc-box">
          <div className="rc-phase-head"><span className="rc-phase-name">{block.name}</span><span className="mono rc-small">{block.length}</span></div>
          <div className="mono rc-phase-range">{block.range}</div>
          <ul className="rc-phase-targets">
            {block.targets.map((t, i) => <li key={i}><Dot colour={t.colour} />{t.text}</li>)}
          </ul>
        </div>
      );
    case 'days':
      return (
        <>
          <div className="rc-days" role="img" aria-label={block.legend.map((l) => l.text).join(', ')}>
            {block.days.map((d, i) => (
              <div key={i} className={`rc-day${d.weekend ? ' weekend' : ''}`}>
                <span className="mono rc-dow">{d.dow}</span>
                <span className="mono rc-date">{d.date}</span>
                <span className="rc-day-dots">
                  {d.dots.map((x, j) => <span key={j} className={!x ? 'empty' : x.ring ? 'ring' : 'full'} style={dot(x?.colour)} />)}
                </span>
              </div>
            ))}
          </div>
          <div className="rc-legend">
            {block.legend.map((l, i) => <span key={i}><span className="rc-dot" style={{ '--c': l.colour ? goalColourCss(l.colour) : 'var(--line-hi)' } as Vars} aria-hidden="true" />{l.text}</span>)}
          </div>
        </>
      );
    case 'draft':
      return (
        <div className="rc-box rc-draft">
          <div className="rc-draft-head"><span className="label">{block.day}</span><span className="mono rc-small">{block.words} words</span></div>
          <p>{block.text}</p>
        </div>
      );
  }
}

function Buttons({ primary, secondary, onPrimary, onSecondary, busy }: {
  primary: string; secondary: string; onPrimary?: () => void; onSecondary?: () => void; busy?: boolean;
}) {
  return (
    <div className="rc-buttons">
      <button type="button" className="rc-btn primary press" aria-disabled={busy || undefined} onClick={busy ? undefined : onPrimary}>{primary}</button>
      {onSecondary && <button type="button" className="rc-btn press" onClick={onSecondary}>{secondary}</button>}
    </div>
  );
}

function DoneRow({ text, undo, locked }: { text: string; undo?: () => void; locked?: boolean }) {
  return (
    <div className="rc-done" role="status">
      <span className={`rc-check${locked ? ' gold' : ''}`} aria-hidden="true">{locked ? <Lock size={14} /> : <Tick />}</span>
      <span className="rc-done-text">{text}</span>
      {undo && <button type="button" className="rc-link accent press" onClick={undo}>Undo</button>}
    </div>
  );
}

export function ProposalCard({ card, actions = {} }: { card: ProposalCardView; actions?: ProposalActions }) {
  const { state } = card;
  if (state === 'dismissed') {
    return (
      <section className="rc-card rc-dismissed" aria-label="Dismissed idea">
        <span className="rc-avatar small" aria-hidden="true"><img src="/img/rocky.webp" alt="" /></span>
        <span className="rc-dismissed-text">{card.dismissedText ?? 'Idea left as it was.'}</span>
        {actions.onShow && <button type="button" className="rc-link press" onClick={actions.onShow}>Show</button>}
      </section>
    );
  }
  const picking = state === 'tweaking' || state === 'checking';
  const text = picking && card.tweakText ? card.tweakText : card.text;
  return (
    <section className={`rc-card${state === 'superseded' ? ' superseded' : ''}`} aria-label={card.title} data-state={state}>
      <div className="rc-who"><RockyAvatar /><span className="label">Rocky · {card.title}</span></div>
      <p className="rc-text">{text}</p>
      {card.blocks.map((b, i) => <Block key={i} block={b} state={state} actions={actions} />)}
      {card.note && state !== 'superseded' && (
        <div className="rc-note">{card.note.lock && <span className="rc-note-icon"><Lock size={14} /></span>}<span>{card.note.text}</span></div>
      )}
      {card.locks && (state === 'pending' || state === 'applying' || picking) && (
        <div className="rc-locks"><span className="rc-locks-icon"><Lock /></span><span>{card.locks}</span></div>
      )}

      {state === 'superseded' && (
        <div className="rc-note"><span className="rc-note-icon"><Refresh size={14} /></span><span>Replaced by a newer idea below.</span></div>
      )}
      {state === 'stale' && (
        <div className="rc-callout"><span className="rc-callout-icon"><Info /></span><span>{card.staleText ?? 'Things changed since.'}</span></div>
      )}
      {state === 'failed' && (
        <div className="rc-note failed"><span className="rc-note-icon"><Info size={14} /></span><span>{card.failedText ?? "Couldn't apply. Nothing changed."}</span></div>
      )}
      {state === 'checking' && (
        <div className="rc-checking" role="status"><Pebbles /><span>{card.checkingText ?? 'Checking…'}</span></div>
      )}

      {(state === 'pending' || state === 'applying') && (
        <Buttons primary={card.applyLabel} secondary="Tweak" onPrimary={actions.onApply} onSecondary={actions.onTweak} busy={state === 'applying'} />
      )}
      {picking && (
        <Buttons primary="Apply changes" secondary="Cancel" onPrimary={actions.onApplyTweak} onSecondary={actions.onCancelTweak} busy={state === 'checking'} />
      )}
      {state === 'stale' && <Buttons primary="Check again" secondary="Leave it" onPrimary={actions.onRecheck} onSecondary={actions.onDismiss} />}
      {state === 'failed' && <Buttons primary="Try again" secondary="Not now" onPrimary={actions.onRetry} onSecondary={actions.onDismiss} />}
      {state === 'applied' && (
        <DoneRow text={card.appliedText} undo={card.undoable && !card.locks ? actions.onUndo : undefined} locked={!card.undoable || !!card.locks} />
      )}
      {state === 'undone' && (
        <div className="rc-done" role="status">
          <span className="rc-check ring" aria-hidden="true"><UndoMark /></span>
          <span className="rc-done-text muted">{card.undoneText ?? 'Undone.'}</span>
          <button type="button" className="rc-link press" onClick={actions.onApply}>Apply again</button>
        </div>
      )}
    </section>
  );
}
