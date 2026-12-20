// Receipt cards (Receipts, AgentChat's "Logged"): what Rocky did at once,
// with Undo or "Open memory". Pure rendering; actions are callbacks.

import type { CSSProperties } from 'react';
import { goalColourCss } from '@erid/core';
import { Dash, Tick, UndoMark } from '../icons';
import type { ReceiptActions, ReceiptCardView, ReceiptItem } from './cardView';
import '../../plans/parts';

type Vars = CSSProperties & Record<`--${string}`, string>;

function Mark({ item }: { item: ReceiptItem }) {
  switch (item.mark) {
    case 'done':
      return <span className="rc-check" aria-hidden="true"><Tick /></span>;
    case 'skipped':
      return <span className="rc-check ring" aria-hidden="true"><Dash /></span>;
    case 'undone':
      return <span className="rc-check ring" aria-hidden="true"><UndoMark /></span>;
    case 'remembered':
      return <span className="rc-check ring" aria-hidden="true"><span className="rc-diamond" /></span>;
    case 'mood':
      return (
        <span className="rc-mood" role="img" aria-label={`Mood ${item.level} of 5`}>
          {[1, 2, 3, 4, 5].map((n) => <span key={n} className={n <= item.level ? 'on' : ''} />)}
        </span>
      );
  }
}

export function ReceiptCard({ card, actions = {} }: { card: ReceiptCardView; actions?: ReceiptActions }) {
  const showFoot = card.foot || (card.undoable && actions.onUndo) || card.openMemory;
  return (
    <section className="rc-card" aria-label={card.label}>
      <div className="rc-receipt-head"><span className="label">{card.label}</span><span className="mono rc-small">{card.time}</span></div>
      <ul className="rc-items">
        {card.items.map((item, i) => (
          <li key={i}>
            <Mark item={item} />
            <div className="rc-item-main">
              <div className="rc-item-title">{item.title}</div>
              {item.meta && (
                <div className="rc-item-meta">
                  {'colour' in item && item.colour && <span className="rc-dot" style={{ '--c': goalColourCss(item.colour) } as Vars} aria-hidden="true" />}
                  {item.meta}
                </div>
              )}
            </div>
          </li>
        ))}
      </ul>
      {showFoot && (
        <div className="rc-foot">
          <span className="rc-foot-text">{card.foot}</span>
          {card.openMemory
            ? <button type="button" className="rc-link press" onClick={actions.onOpenMemory}>Open memory</button>
            : card.undoable && actions.onUndo && <button type="button" className="rc-link accent press" onClick={actions.onUndo}>Undo</button>}
        </div>
      )}
    </section>
  );
}
