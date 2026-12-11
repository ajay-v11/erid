import { useState } from 'react';
import { formatClock, pausedMessage, spokenClock, usePasskeySignIn, usePasswordSignIn, wrongMessage } from '@erid/core';
import { Alert, NextButton, PasskeyButton, TopBar, Title } from '../ui/parts';
import { CodeDigits, PasswordField } from '../ui/inputs';

export function SignInPassword() {
  const s = usePasswordSignIn();
  const pk = usePasskeySignIn();
  const [password, setPassword] = useState('');
  const [code, setCode] = useState('');
  const v = s.view;
  const bad = v.kind === 'wrong';
  const ready = s.canSubmit(password, code);

  return (
    <main className="screen">
      <div className="screen-top">
        <TopBar to="/signin" label="Back to passkey sign-in" title="Sign in" />
        <Title lead="Password" rest="and code." />
        <p className="sub">For when your passkey isn't at hand.</p>

        {v.kind === 'paused' ? (
          <div className="panel fade" style={{ marginTop: 32 }}>
            <div className="label">Sign-in paused</div>
            <div className="mono" role="timer" aria-label={`${spokenClock(s.secondsLeft)} left`} style={{ marginTop: 12, fontSize: 40, lineHeight: '44px', letterSpacing: '-0.02em', color: 'var(--ink)' }}>
              {formatClock(s.secondsLeft)}
            </div>
            <p style={{ margin: '8px 0 0', fontSize: 15, lineHeight: '22px', color: 'var(--ink2)' }}>{pausedMessage}</p>
          </div>
        ) : (
          <form
            id="pwform"
            className="fade"
            style={{ marginTop: 32 }}
            onSubmit={(e) => {
              e.preventDefault();
              s.submit(password, code);
            }}
          >
            <label htmlFor="pw" className="label">
              Password
            </label>
            <PasswordField id="pw" value={password} onChange={setPassword} autoComplete="current-password" bad={bad} autoFocus />
            <div className="label" id="codelbl" style={{ marginTop: 24 }}>
              Authenticator code
            </div>
            <CodeDigits value={code} onChange={setCode} labelledBy="codelbl" bad={bad} />
            {v.kind === 'wrong' && <Alert>{wrongMessage(v.triesLeft)}</Alert>}
            {v.kind === 'busy' && <Alert>The server is busy. Try again in a moment.</Alert>}
            {v.kind === 'failed' && <Alert>Something went wrong. Try again.</Alert>}
            {pk.failed && <Alert>That passkey didn't work.</Alert>}
          </form>
        )}
      </div>

      <div className="screen-bottom">
        {v.kind === 'paused' ? (
          <PasskeyButton
            label="Sign in with passkey"
            waiting={pk.waiting}
            waitingLabel="Touch the sensor"
            waitingAria="Waiting for your fingerprint. Tap to cancel."
            onStart={pk.start}
            onCancel={pk.cancel}
          />
        ) : (
          <NextButton
            label="Sign in"
            disabled={!ready}
            busy={s.submitting}
            onClick={() => s.submit(password, code)}
          />
        )}
        <p className="foot">The code is the 6 digits in your authenticator app.</p>
      </div>
    </main>
  );
}
