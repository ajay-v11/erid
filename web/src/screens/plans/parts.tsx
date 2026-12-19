// Shared pieces of the Plans screens. They only render.

import type { CSSProperties, ReactNode } from 'react';
import { goalColourCss, goalColours, goalColourToken, goalColourVariables, goalIcon, goalTexture, type GoalIcon } from '@erid/core';
import { Alert } from '../../ui/parts';
import { MainNav } from '../../ui/nav';
import './plans.css';

// Goal colours as CSS variables (--goal-dsa …), dark by default, light on request.
// The values live in @erid/core so a native client can share them.
if (typeof document !== 'undefined' && !document.querySelector('style[data-erid=goal-colours]')) {
  const block = (vars: Record<string, string>) => Object.entries(vars).map(([k, v]) => `${k}:${v};`).join('');
  const el = document.createElement('style');
  el.dataset.erid = 'goal-colours';
  el.textContent = `:root{${block(goalColourVariables('dark'))}}@media (prefers-color-scheme: light){:root{${block(goalColourVariables('light'))}}}`;
  document.head.appendChild(el);
}

type P = { size?: number };
const svg = (size: number, sw = 1.6) => ({
  width: size, height: size, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: sw,
  strokeLinecap: 'round' as const, strokeLinejoin: 'round' as const, 'aria-hidden': true,
});

export const SunIcon = ({ size = 24 }: P) => (
  <svg {...svg(size)}><circle cx="12" cy="12" r="4" /><path d="M12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6 7 7M17 17l1.4 1.4M5.6 18.4 7 17M17 7l1.4-1.4" /></svg>
);
export const LayersIcon = ({ size = 24 }: P) => (
  <svg {...svg(size)}><path d="M12 3 3 8l9 5 9-5-9-5z" /><path d="M3 12.5l9 5 9-5M3 16.5l9 5 9-5" /></svg>
);
export const RockyNavIcon = ({ size = 24 }: P) => (
  <svg {...svg(size)}><path d="M6 5h12l3 4.5-2.5 6.5H11l-4 3.5v-3.5H5.5L3 9.5z" /><circle cx="9" cy="10.5" r=".6" fill="currentColor" stroke="none" /><circle cx="12" cy="10.5" r=".6" fill="currentColor" stroke="none" /><circle cx="15" cy="10.5" r=".6" fill="currentColor" stroke="none" /></svg>
);
export const ArrowLeft = ({ size = 24 }: P) => <svg {...svg(size)}><path d="M19 12H5M11 6l-6 6 6 6" /></svg>;
export const Pencil = ({ size = 24 }: P) => <svg {...svg(size)}><path d="M4 20h4L19 9l-4-4L4 16v4zM13.5 6.5l4 4" /></svg>;
export const Chevron = ({ size = 18, sw = 1.6 }: P & { sw?: number }) => <svg {...svg(size, sw)}><path d="M9 6l6 6-6 6" /></svg>;
export const PlusIcon = ({ size = 24 }: P) => <svg {...svg(size)}><path d="M12 5v14M5 12h14" /></svg>;
export const MinusIcon = ({ size = 14 }: P) => <svg {...svg(size)}><path d="M6 12h12" /></svg>;
export const CloseIcon = ({ size = 18 }: P) => <svg {...svg(size)}><path d="M6 6l12 12M18 6L6 18" /></svg>;
export const LockIcon = ({ size = 20 }: P) => <svg {...svg(size)}><rect x="5" y="11" width="14" height="9" rx="2.5" /><path d="M8 11V8a4 4 0 0 1 8 0v3" /></svg>;
export const CheckIcon = ({ size = 12, sw = 3 }: P & { sw?: number }) => <svg {...svg(size, sw)}><path d="M5 12.5l4.5 4.5L19 7.5" /></svg>;
export const Grip = ({ size = 18 }: P) => (
  <svg width={size} height={size} viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
    <circle cx="9" cy="6" r="1.5" /><circle cx="15" cy="6" r="1.5" /><circle cx="9" cy="12" r="1.5" />
    <circle cx="15" cy="12" r="1.5" /><circle cx="9" cy="18" r="1.5" /><circle cx="15" cy="18" r="1.5" />
  </svg>
);
export const ArrowUp = ({ size = 22 }: P) => <svg {...svg(size)}><path d="M12 19V6M6 11l6-6 6 6" /></svg>;
export const ArrowDown = ({ size = 22 }: P) => <svg {...svg(size)}><path d="M12 5v13M6 13l6 6 6-6" /></svg>;
export const LegsIcon = ({ size = 22 }: P) => <svg {...svg(size)}><path d="M9 4l-1 8 3 8M15 4l1 8-3 8M8 12h8" /></svg>;

const goalIconPaths: Record<GoalIcon, ReactNode> = {
  graph: <><circle cx="6" cy="6" r="2.2" /><circle cx="18" cy="8" r="2.2" /><circle cx="9" cy="18" r="2.2" /><path d="M8 6.4l8 1.2M7 8l1.5 7.8M16.6 9.8L10.8 16.6" /></>,
  dumbbell: <path d="M6.5 7v10M17.5 7v10M3.5 9.5v5M20.5 9.5v5M6.5 12h11" />,
  book: <path d="M12 6.5C10 5 7 4.6 4 5v13c3-.4 6 0 8 1.5 2-1.5 5-1.9 8-1.5V5c-3-.4-6 0-8 1.5zM12 6.5v13" />,
  pen: <path d="M4 20h4L19 9l-4-4L4 16v4zM13.5 6.5l4 4" />,
  spark: <path d="M12 3v4M12 17v4M3 12h4M17 12h4M6 6l2.5 2.5M15.5 15.5 18 18M6 18l2.5-2.5M15.5 8.5 18 6" />,
};

export function GoalGlyph({ icon, size = 22 }: { icon: string; size?: number }) {
  return <svg {...svg(size)}>{goalIconPaths[goalIcon(icon)]}</svg>;
}

/** The white tile with the goal's icon (hero rows). On the Plans hero the
    icon keeps the goal's colour; the goal detail tile stays ink. */
export function GoalTile({ icon, colour }: { icon: string; colour?: string }) {
  const token = colour ? goalColourToken(colour) : undefined;
  const ink = token ? goalColours[token].light : undefined;
  return <span className="p-tile" style={ink ? { color: ink } : undefined} aria-hidden="true"><GoalGlyph icon={icon} /></span>;
}

export const colourStyle = (colour: string): CSSProperties => ({ '--c': goalColourCss(colour) } as CSSProperties);

export function Dot({ colour, hollow }: { colour?: string; hollow?: boolean }) {
  return <span className={`p-dot${hollow ? ' hollow' : ''}`} style={colour ? colourStyle(colour) : undefined} aria-hidden="true" />;
}

export function Bar({ percent, colour, animate = true }: { percent: number; colour: string; animate?: boolean }) {
  return (
    <span className="p-track" style={colourStyle(colour)} aria-hidden="true">
      <span className={`p-fill${animate ? ' grow' : ''}`} style={{ width: `${Math.max(0, Math.min(100, percent))}%` }} />
    </span>
  );
}

/** The textured hero: badge, the big figure with its caption, and one line. */
export function Hero({ label, texture, badge, big, caption, line, children }: {
  label: string; texture: string; badge: string; big: string; caption: string; line: string; children?: ReactNode;
}) {
  return (
    <section className="p-hero" aria-label={label}>
      <div className={`p-tex silk-${goalTexture(texture)}`}>
        <span className="p-badge">{badge}</span>
        <div className="p-big"><span className="p-hero-num">{big}</span><span className="p-hero-cap">{caption}</span></div>
        <div className="p-hero-line">{line}</div>
      </div>
      {children}
    </section>
  );
}

/** The phone tab bar from the Plans board; the shared nav keeps all four tabs aligned. */
export function PlansNav() {
  return <MainNav current="plans" />;
}

export function Pending({ error, label, retry }: { error?: boolean; label: string; retry: () => void }) {
  return error
    ? <Alert>Couldn't load {label}. <button type="button" className="j-text-button" onClick={retry}>Try again</button></Alert>
    : <div className="panel j-placeholder" role="status"><span className="pulse">Loading {label}…</span></div>;
}

/** The round tick used on roadmap and session rows. */
export function Tick({ done, label, onToggle, busy, current, colour, full }: {
  done: boolean; label: string; onToggle?: () => void; busy?: boolean; current?: boolean; colour?: string; full?: boolean;
}) {
  const face = done
    ? <span className="p-check on"><CheckIcon /></span>
    : current
      ? <span className="p-check current" style={colour ? colourStyle(colour) : undefined}><span /></span>
      : <span className={`p-check${full ? ' full' : ''}`}>{!full && <span className="p-ring" />}</span>;
  if (!onToggle) return <span className="p-tick" aria-hidden="true">{face}</span>;
  return (
    <button type="button" className="p-tick press" role="checkbox" aria-checked={done} aria-label={label} disabled={busy} onClick={onToggle}>
      {face}
    </button>
  );
}
