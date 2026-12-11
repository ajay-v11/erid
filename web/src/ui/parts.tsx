// Small building blocks shared by the auth screens. They only render.

import type { ReactNode, Ref } from 'react';
import { Link } from 'react-router';
import { ChevronLeft, ChevronRight, Fingerprint, Info, Mark, Terminal } from './icons';

export function Brand({ onSky = false, dim = false }: { onSky?: boolean; dim?: boolean }) {
  return (
    <div className={`brand${onSky ? ' on-sky' : ''}${dim ? ' dim' : ''}`}>
      <Mark />
      <span className="brand-name">Erid</span>
    </div>
  );
}

export function Title({ lead, rest, className = '', headingRef }: {
  lead: string; rest: string; className?: string; headingRef?: Ref<HTMLHeadingElement>;
}) {
  return (
    <h1 ref={headingRef} tabIndex={headingRef ? -1 : undefined} className={`title ${className}`}>
      <span className="lead">{lead}</span> <span className="rest">{rest}</span>
    </h1>
  );
}

export function TopBar({ to, label, title }: { to: string; label: string; title: string }) {
  return (
    <div className="topbar">
      <Link to={to} aria-label={label} className="back">
        <ChevronLeft />
      </Link>
      <span className="topbar-title">{title}</span>
    </div>
  );
}

export function Alert({ children }: { children: ReactNode }) {
  return (
    <div className="alert fade" role="alert">
      <span className="alert-icon">
        <Info />
      </span>
      <span>{children}</span>
    </div>
  );
}

export function Command({ text }: { text: string }) {
  return (
    <div className="panel cmd">
      <span className="tile">
        <Terminal />
      </span>
      <span className="mono cmd-text">{text}</span>
    </div>
  );
}

/** The step header of setup: bars, "2 of 3", and a back arrow on later steps. */
export function Steps({ index, of, onBack }: { index: number; of: number; onBack?: () => void }) {
  return (
    <header className={`steps${onBack ? ' with-back' : ''}`}>
      {onBack && (
        <button type="button" className="back press" aria-label="Back" onClick={onBack}>
          <ChevronLeft />
        </button>
      )}
      <div className="steps-bar" role="img" aria-label={`Step ${index} of ${of}`}>
        {Array.from({ length: of }, (_, i) => (
          <span key={i} className={i < index ? 'on' : ''} />
        ))}
      </div>
      <span className="mono steps-count">
        {index} of {of}
      </span>
    </header>
  );
}

export function Dots() {
  return (
    <span className="dot3" aria-hidden="true">
      <span />
      <span />
      <span />
    </span>
  );
}

/** The primary passkey button, idle or waiting ("Touch the sensor…"). */
export function PasskeyButton(props: {
  label: string;
  waiting: boolean;
  waitingLabel: string;
  waitingAria: string;
  onStart: () => void;
  onCancel: () => void;
}) {
  if (props.waiting) {
    return (
      <button type="button" className="btn btn-primary center press" onClick={props.onCancel} aria-label={props.waitingAria}>
        <span className="ring ring-wrap">
          <Fingerprint />
        </span>
        <span>{props.waitingLabel}</span>
        <Dots />
      </button>
    );
  }
  return (
    <button type="button" className="btn btn-primary press" onClick={props.onStart}>
      <Fingerprint />
      <span className="grow">{props.label}</span>
      <ChevronRight />
    </button>
  );
}

/** A full-width primary button with the label left and a chevron right. */
export function NextButton(props: {
  label: string; disabled?: boolean; busy?: boolean; onClick?: () => void; type?: 'button' | 'submit'; buttonRef?: Ref<HTMLButtonElement>;
}) {
  const off = props.disabled || props.busy;
  return (
    <button
      ref={props.buttonRef}
      type={props.type ?? 'button'}
      className="btn btn-primary split press"
      aria-disabled={off ? 'true' : 'false'}
      onClick={(e) => {
        if (off) {
          e.preventDefault();
          return;
        }
        props.onClick?.();
      }}
    >
      <span>
        {props.label}
        {props.busy && <Dots />}
      </span>
      <ChevronRight />
    </button>
  );
}
