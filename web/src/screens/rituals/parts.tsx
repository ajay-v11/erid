import type { CSSProperties, ReactNode } from 'react';
import { Link } from 'react-router';
import { goalColourCss, type Goal } from '@erid/core';
import { Check, ChevronLeft, ChevronRight, Close, Plus } from '../../ui/icons';
import { Alert } from '../../ui/parts';

export function Frame({ children, action, className = '' }: {
  children: ReactNode; action?: ReactNode; className?: string;
}) {
  return <main className={`ritual ${className}`}>
    <div className="ritual-body">{children}</div>
    {action && <footer className="ritual-actions">{action}</footer>}
  </main>;
}

export function Header({ title, meta, to = '/plans', close, back, busy }: {
  title?: string; meta?: ReactNode; to?: string; close?: boolean; back?: () => void; busy?: boolean;
}) {
  const label = close ? 'Close evening ritual' : 'Back';
  const icon = close ? <Close size={24} /> : <ChevronLeft />;
  return <header className="ritual-header">
    {back
      ? <button type="button" className="ritual-icon" aria-label={label} disabled={busy} onClick={back}>{icon}</button>
      : <Link className="ritual-icon" aria-label={label} to={to}>{icon}</Link>}
    {title && <span className="ritual-bar-title">{title}</span>}
    <span className="mono ritual-meta">{meta}</span>
  </header>;
}

export function Heading({ lead, rest, children }: { lead: string; rest: string; children?: ReactNode }) {
  return <>
    <h1 className="title ritual-title" tabIndex={-1} autoFocus><strong>{lead}</strong> <span>{rest}</span></h1>
    {children && <p className="ritual-sub">{children}</p>}
  </>;
}

export function Primary({ children, onClick, disabled, busy, next, to }: {
  children: ReactNode; onClick?: () => void; disabled?: boolean; busy?: boolean; next?: boolean; to?: string;
}) {
  const className = `ritual-button ritual-primary press${next ? ' ritual-next' : ''}`;
  const content = <>{busy ? 'Saving…' : children}{next && <ChevronRight />}</>;
  return to
    ? <Link className={className} to={to}>{content}</Link>
    : <button type="button" className={className} onClick={onClick} disabled={disabled || busy}>{content}</button>;
}

export function Pending({ label, error, retry }: { label: string; error: boolean; retry: () => void }) {
  return <Frame><Header to="/" />{error
    ? <Alert>Couldn’t load {label}. <button type="button" className="ritual-inline" onClick={retry}>Try again</button></Alert>
    : <p role="status" className="ritual-sub">Loading {label}…</p>}</Frame>;
}

export function Lock() {
  return <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" aria-hidden="true">
    <rect x="5" y="11" width="14" height="9" rx="2.5" /><path d="M8.5 11V8a3.5 3.5 0 0 1 7 0v3" />
  </svg>;
}

/** The six-dot drag handle on tomorrow's plan. */
export function Grip({ ink }: { ink?: boolean }) {
  return <svg width="14" height="20" viewBox="0 0 14 20" fill="currentColor" aria-hidden="true" className={ink ? 'grip-ink' : undefined}>
    <circle cx="4" cy="4" r="1.6" /><circle cx="10" cy="4" r="1.6" />
    <circle cx="4" cy="10" r="1.6" /><circle cx="10" cy="10" r="1.6" />
    <circle cx="4" cy="16" r="1.6" /><circle cx="10" cy="16" r="1.6" />
  </svg>;
}

/** The helmet mark over the Astrophage scene. */
export function Helmet({ size = 20 }: { size?: number }) {
  return <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6"
    strokeLinejoin="round" strokeLinecap="round" aria-hidden="true">
    <path d="M12 9.4 16.4 11.5 17.5 16.2 14.4 20H9.6L6.5 16.2 7.6 11.5z" />
    <path d="M8.2 11.6 12 15.4l4.6-2.2M12 15.4l-1.6 5" />
    <path d="M3 13.5a9 9 0 0 1 18 0" /><circle cx="12" cy="4.5" r="1.4" fill="currentColor" stroke="none" />
  </svg>;
}

export function Calendar({ size = 22 }: { size?: number }) {
  return <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6"
    strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <rect x="4" y="5.5" width="16" height="14" rx="2.5" /><path d="M4 10h16M8.5 3.5v4M15.5 3.5v4" />
  </svg>;
}

export function CheckCircle({ checked, large }: { checked?: boolean; large?: boolean }) {
  return <span className={`ritual-check${checked ? ' checked' : ''}${large ? ' large' : ''}`} aria-hidden="true">
    {checked && <Check size={large ? 22 : 13} />}
  </span>;
}

export function goalColour(goal?: Goal) {
  return goalColourCss(goal?.colour ?? '');
}

export function GoalDot({ goal }: { goal?: Goal }) {
  return <span className="ritual-dot" aria-hidden="true" style={{ backgroundColor: goalColour(goal) }} />;
}

export function Bar({ percent, goal }: { percent: number; goal?: Goal }) {
  return <div className="ritual-track" aria-hidden="true">
    <span style={{ width: `${percent}%`, backgroundColor: goalColour(goal) }} />
  </div>;
}

export function Hero({ label, chip, score, unit, caption, children }: {
  label: string; chip: string; score: number | null; unit: string; caption?: string; children?: ReactNode;
}) {
  return <section className="ritual-hero panel" aria-label={label}>
    <div className="ritual-silk">
      <span className="ritual-hero-chip">{chip}</span>
      <div className="ritual-hero-measure"><span className="ritual-metal">{score === null ? '—' : `${score}%`}</span><span>{unit}</span></div>
      {caption && <p>{caption}</p>}
    </div>
    {children}
  </section>;
}

export function Stepper({ title, value, change, min = 0, max = 10000, disabled }: {
  title: string; value: number; change: (value: number) => void; min?: number; max?: number; disabled?: boolean;
}) {
  return <span className="ritual-stepper">
    <button type="button" aria-label={`Fewer: ${title}`} disabled={disabled || value <= min} onClick={() => change(value - 1)}><span>−</span></button>
    <output className="mono" aria-label={title}>{value}</output>
    <button type="button" aria-label={`More: ${title}`} disabled={disabled || value >= max} onClick={() => change(value + 1)}><span><Plus size={14} /></span></button>
  </span>;
}

export function Motes({ count = 34 }: { count?: number }) {
  return <div className="ritual-motes" aria-hidden="true">
    {Array.from({ length: count }, (_, i) => <span key={i} style={{
      '--x': `${(i * 61 + 17) % 100}%`, '--y': `${(i * 173 + 91) % 540}px`,
      '--size': `${i % 9 === 0 ? 11 : 3 + i % 5}px`, '--drift': `${10 + i % 8}s`,
      '--delay': `${-i * 1.7}s`, opacity: .25 + i % 5 / 12,
    } as CSSProperties} />)}
  </div>;
}
