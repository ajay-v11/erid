import { useMemo, useState, type ReactNode } from 'react';
import { Navigate, useNavigate } from 'react-router';
import { encode } from 'uqr';
import {
  canGoBack,
  checkPassword,
  codeComplete,
  fixed,
  formatCodeInput,
  groupSecret,
  setupMessages,
  setupProgress,
  useSetupFlow,
  useStage,
} from '@erid/core';
import { Alert, Brand, Command, NextButton, PasskeyButton, Steps, Title } from '../ui/parts';
import { CodeDigits, PasswordField } from '../ui/inputs';
import { Check, ChevronRight, Copy, Fingerprint, Key, Shield } from '../ui/icons';
import { SkyStrip } from '../ui/sky';

type Flow = ReturnType<typeof useSetupFlow>;

export function Setup() {
  const flow = useSetupFlow();
  const stage = useStage();
  if (stage.kind === 'signedIn' && flow.state.step !== 'done') return <Navigate to="/" replace />;

  const header = (() => {
    const p = setupProgress(flow.state.step);
    if (!p) return null;
    return <Steps index={p.index} of={p.of} onBack={canGoBack(flow.state.step) ? flow.back : undefined} />;
  })();

  switch (flow.state.step) {
    case 'code':
      return <SetupCode flow={flow} />;
    case 'passkey':
      return <SetupPasskey flow={flow} header={header} />;
    case 'password':
      return <SetupPassword flow={flow} header={header} />;
    case 'authenticator':
      return <SetupAuthenticator flow={flow} header={header} />;
    case 'done':
      return <SetupDone flow={flow} />;
  }
}

function SetupCode({ flow }: { flow: Flow }) {
  const [code, setCode] = useState('');
  const err = flow.state.error;
  const ready = codeComplete(code);
  const submit = () => ready && !flow.pending && flow.redeem(code);
  return (
    <main className="screen">
      <SkyStrip />
      <div className="screen-top">
        <Brand onSky />
        <Title className="below-strip" lead="Set up" rest="sign-in." />
        <p className="sub">Erid has no ways in yet. A one-time code from the server starts setup.</p>
        <div className="label" style={{ marginTop: 24 }}>
          On the server, run
        </div>
        <Command text="erid auth setup" />
        <form
          className={`panel${err === 'invalid_code' ? ' bad' : ''}`}
          style={{ marginTop: 24 }}
          onSubmit={(e) => {
            e.preventDefault();
            submit();
          }}
        >
          <label htmlFor="setupcode" className="label">
            Setup code
          </label>
          <input
            id="setupcode"
            className="mono code-input"
            type="text"
            value={code}
            placeholder="XXX-XXX"
            maxLength={7}
            autoComplete="one-time-code"
            autoCapitalize="characters"
            spellCheck={false}
            autoFocus
            onChange={(e) => {
              setCode(formatCodeInput(e.currentTarget.value));
              if (err) flow.clearError();
            }}
          />
        </form>
        {err && <Alert>{setupMessages[err]}</Alert>}
      </div>
      <div className="screen-bottom">
        <p className="foot foot-above">The code works once, on this phone, for 10 minutes.</p>
        <NextButton label="Continue" disabled={!ready} busy={flow.pending} onClick={submit} />
      </div>
    </main>
  );
}

function SetupPasskey({ flow, header }: { flow: Flow; header: ReactNode }) {
  return (
    <main className="screen">
      <div className="screen-top">
        {header}
        <Title lead="Create" rest="a passkey." />
        <p className="sub">Sign in with your fingerprint or face. Nothing to remember.</p>
        <div className="panel" style={{ marginTop: 32, padding: '32px 16px 24px', display: 'flex', flexDirection: 'column', alignItems: 'center', textAlign: 'center' }}>
          <span aria-hidden="true" style={{ width: 72, height: 72, borderRadius: 36, background: 'var(--panel2)', color: 'var(--ink)', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
            <Fingerprint size={28} />
          </span>
          <p style={{ margin: '16px 0 0', fontSize: 15, lineHeight: '22px', color: 'var(--ink2)' }}>
            Your phone checks your fingerprint or face. Erid never sees it.
          </p>
        </div>
        {flow.state.error && <Alert>{setupMessages[flow.state.error]}</Alert>}
      </div>
      <div className="screen-bottom">
        <PasskeyButton
          label="Create passkey"
          waiting={flow.waitingPasskey}
          waitingLabel="Touch the sensor"
          waitingAria="Waiting for your fingerprint. Tap to cancel."
          onStart={flow.createPasskey}
          onCancel={flow.cancelPasskey}
        />
        <button type="button" className="btn-ghost press" onClick={flow.skipPasskey} disabled={flow.waitingPasskey}>
          Skip for now
        </button>
        <p className="foot" style={{ marginTop: 4 }}>
          A password and code are set up next either way.
        </p>
      </div>
    </main>
  );
}

function SetupPassword({ flow, header }: { flow: Flow; header: ReactNode }) {
  const [pw, setPw] = useState('');
  const [repeat, setRepeat] = useState('');
  const [touched, setTouched] = useState(false);
  const c = checkPassword(pw, repeat, touched);
  const submit = () => c.canContinue && !flow.pending && flow.setPassword(pw);
  return (
    <main className="screen">
      <form
        className="screen-top"
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
      >
        {header}
        <Title lead="Set" rest="a password." />
        <p className="sub">For when your passkey isn't at hand.</p>
        <label htmlFor="npw" className="label" style={{ marginTop: 32 }}>
          New password
        </label>
        <PasswordField id="npw" value={pw} onChange={setPw} autoComplete="new-password" autoFocus />
        <label htmlFor="rpw" className="label" style={{ marginTop: 24 }}>
          Repeat it
        </label>
        <PasswordField id="rpw" value={repeat} onChange={setRepeat} onBlur={() => setTouched(true)} autoComplete="new-password" bad={c.showMismatch} />
        <div className="hint">
          <span className={`hint-icon${c.longEnough ? ' ok' : ''}`}>
            <Check />
          </span>
          <span>
            Long is better than clever. At least 12 characters; this one has <span className="mono">{c.length}</span>.
          </span>
        </div>
        {c.showMismatch && <Alert>These two don't match yet.</Alert>}
        {flow.state.error && <Alert>{setupMessages[flow.state.error]}</Alert>}
        <button type="submit" hidden />
      </form>
      <div className="screen-bottom">
        <NextButton label="Continue" disabled={!c.canContinue} busy={flow.pending} onClick={submit} />
        <p className="foot">Keep it in your password manager.</p>
      </div>
    </main>
  );
}

function Qr({ text }: { text: string }) {
  const path = useMemo(() => {
    const qr = encode(text, { ecc: 'M', border: 0 });
    let d = '';
    qr.data.forEach((row, y) => {
      let x = 0;
      while (x < row.length) {
        if (!row[x]) {
          x++;
          continue;
        }
        let w = 1;
        while (row[x + w]) w++;
        d += `M${x} ${y}h${w}v1h-${w}z`;
        x += w;
      }
    });
    return { d, size: qr.size };
  }, [text]);
  return (
    <svg width="116" height="116" viewBox={`0 0 ${path.size} ${path.size}`} shapeRendering="crispEdges" aria-hidden="true">
      <path fill={fixed.qrInk} d={path.d} />
    </svg>
  );
}

function SetupAuthenticator({ flow, header }: { flow: Flow; header: ReactNode }) {
  const [code, setCode] = useState('');
  const [copied, setCopied] = useState(false);
  const totp = flow.state.totp;
  const err = flow.state.error;
  const lines = totp ? groupSecret(totp.secret) : [];
  const submit = (v = code) => v.length === 6 && !flow.pending && totp && flow.confirm(v);
  return (
    <main className="screen">
      <div className="screen-top">
        {header}
        <Title lead="Add Erid" rest="to your authenticator app." />
        <div className="panel qr-panel">
          <div className="qr" role="img" aria-label="QR code to scan with your authenticator app">
            {totp && <Qr text={totp.uri} />}
          </div>
          <div className="qr-side">
            <div className="label">Or type this key</div>
            <div className="mono secret" aria-label={`Key ${lines.join(' ')}`} data-testid="totp-secret" data-secret={totp?.secret ?? ''}>
              {lines.map((l, i) => (
                <div key={i}>{l}</div>
              ))}
            </div>
            <button
              type="button"
              className="btn-small press"
              disabled={!totp}
              onClick={() => {
                if (!totp) return;
                void navigator.clipboard?.writeText(totp.secret).then(() => setCopied(true), () => setCopied(false));
              }}
            >
              <Copy />
              <span>{copied ? 'Copied' : 'Copy'}</span>
            </button>
          </div>
        </div>
        <div className="label" id="codelbl" style={{ marginTop: 24 }}>
          Enter the code it shows
        </div>
        <CodeDigits
          value={code}
          onChange={(v) => {
            setCode(v);
            if (err) flow.clearError();
          }}
          labelledBy="codelbl"
          bad={err === 'wrong_code'}
        />
        {err && <Alert>{setupMessages[err]}</Alert>}
      </div>
      <div className="screen-bottom">
        <NextButton label="Finish" disabled={code.length !== 6 || !totp} busy={flow.pending} onClick={() => submit()} />
        <p className="foot">The code changes every 30 seconds.</p>
      </div>
    </main>
  );
}

function SetupDone({ flow }: { flow: Flow }) {
  const nav = useNavigate();
  return (
    <main className="screen">
      <SkyStrip />
      <div className="screen-top">
        <Brand onSky />
        <Title className="below-strip" lead="You're" rest="in." />
        <p className="sub">Sign-in is set up. These are your ways in now.</p>
        <div className="label" style={{ marginTop: 24 }}>
          Ways in
        </div>
        <div className="list">
          {flow.ways.map((w) => (
            <div key={w.key} className="li inset">
              <div className="row">
                <span className="tile">{w.key === 'passkey' ? <Fingerprint size={20} /> : <Key />}</span>
                <div className="row-main">
                  <div className="row-title">{w.name}</div>
                  <div className="row-meta">{w.meta}</div>
                </div>
                <span className={`tick${w.done ? '' : ' off'}`}>
                  <Check size={20} />
                </span>
              </div>
            </div>
          ))}
        </div>
        <div className="panel" style={{ marginTop: 16, display: 'flex', gap: 12, alignItems: 'flex-start' }}>
          <span className="tile">
            <Shield />
          </span>
          <div className="row-main">
            <div className="row-title">Keep the break-glass kit</div>
            <p style={{ margin: '2px 0 0', fontSize: 13, lineHeight: '18px', color: 'var(--muted)' }}>
              In your password manager: a second SSH key, the backup key, and how to reach the server. It's the way back if this phone is lost.
            </p>
          </div>
        </div>
      </div>
      <div className="screen-bottom">
        <button type="button" className="btn btn-primary press" onClick={() => nav('/', { replace: true })}>
          <span className="grow">Open Erid</span>
          <ChevronRight />
        </button>
      </div>
    </main>
  );
}
