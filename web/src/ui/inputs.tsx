import { useRef, useState } from 'react';
import { Eye } from './icons';

/** Six one-digit boxes for an authenticator code. */
export function CodeDigits(props: {
  value: string;
  onChange: (v: string) => void;
  onComplete?: (v: string) => void;
  bad?: boolean;
  labelledBy: string;
  autoFocus?: boolean;
}) {
  const refs = useRef<(HTMLInputElement | null)[]>([]);
  const digits = Array.from({ length: 6 }, (_, i) => props.value[i] ?? '');

  const set = (next: string, focus: number) => {
    const v = next.replace(/\D/g, '').slice(0, 6);
    props.onChange(v);
    refs.current[Math.min(focus, 5)]?.focus();
    if (v.length === 6) props.onComplete?.(v);
  };

  return (
    <div className={`digits${props.bad ? ' bad' : ''}`} role="group" aria-labelledby={props.labelledBy}>
      {digits.map((d, i) => (
        <input
          key={i}
          ref={(el) => {
            refs.current[i] = el;
          }}
          className="digit mono"
          type="text"
          inputMode="numeric"
          autoComplete={i === 0 ? 'one-time-code' : 'off'}
          maxLength={6}
          aria-label={`Digit ${i + 1}`}
          autoFocus={props.autoFocus && i === 0}
          value={d}
          onFocus={(e) => e.currentTarget.select()}
          onChange={(e) => {
            let typed = e.currentTarget.value.replace(/\D/g, '');
            if (!typed) {
              set(props.value.slice(0, i) + props.value.slice(i + 1), i);
              return;
            }
            // Typing over a filled box, or pasting several digits, fills from here.
            if (d && typed.length === 2 && typed.startsWith(d)) typed = typed.slice(1);
            const pos = Math.min(i, props.value.length);
            const merged = (props.value.slice(0, pos) + typed + props.value.slice(pos + typed.length)).slice(0, 6);
            set(merged, pos + typed.length);
          }}
          onKeyDown={(e) => {
            if (e.key === 'Backspace' && !d && i > 0) {
              e.preventDefault();
              set(props.value.slice(0, i - 1) + props.value.slice(i), i - 1);
            } else if (e.key === 'ArrowLeft' && i > 0) refs.current[i - 1]?.focus();
            else if (e.key === 'ArrowRight' && i < 5) refs.current[i + 1]?.focus();
          }}
        />
      ))}
    </div>
  );
}

/** A password box with a show/hide button. */
export function PasswordField(props: {
  id: string;
  value: string;
  onChange: (v: string) => void;
  onBlur?: () => void;
  autoComplete: 'current-password' | 'new-password';
  bad?: boolean;
  autoFocus?: boolean;
}) {
  const [shown, setShown] = useState(false);
  return (
    <div className={`field${props.bad ? ' bad' : ''}`}>
      <input
        id={props.id}
        type={shown ? 'text' : 'password'}
        value={props.value}
        autoComplete={props.autoComplete}
        autoFocus={props.autoFocus}
        spellCheck={false}
        autoCapitalize="off"
        onChange={(e) => props.onChange(e.currentTarget.value)}
        onBlur={props.onBlur}
      />
      <button
        type="button"
        className="icon-btn"
        aria-label={shown ? 'Hide password' : 'Show password'}
        aria-pressed={shown}
        onClick={() => setShown((s) => !s)}
      >
        <Eye off={shown} />
      </button>
    </div>
  );
}
