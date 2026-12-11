import { useNavigate } from 'react-router';
import { formatClock, splitCode, spokenCode, usePairing } from '@erid/core';
import { Alert, Brand, Command, Title } from '../ui/parts';

const problems = {
  too_many_pending: 'Too many devices are waiting to be added. Erid tries again in a minute.',
  rate_limited: 'Too many new codes from this network. Erid tries again in a few minutes.',
  failed: "Couldn't reach Erid. Trying again shortly.",
};

export function NewDevice() {
  const nav = useNavigate();
  const p = usePairing();
  const [a, b] = p.code ? splitCode(p.code) : ['···', '···'];
  const full = p.code ? `${a}-${b}` : '';

  return (
    <main className="screen">
      <div className="screen-top">
        <Brand dim />
        <Title lead="New device." rest="Add it?" />
        <p className="sub">Erid only opens on devices you've added. Add this one from the server.</p>

        <div className="panel" style={{ marginTop: 24 }}>
          <div className="label">Pairing code</div>
          <div className="mono big-code" aria-label={p.code ? `Pairing code ${spokenCode(p.code)}` : 'Getting a code'} data-testid="pairing-code">
            {a}
            <span className="dash">-</span>
            {b}
          </div>
          <div className="status" aria-live="polite">
            <span className="dot pulse" aria-hidden="true" />
            <span>
              {p.paired ? (
                'Added. Opening…'
              ) : p.code ? (
                <>
                  Waiting for approval · expires in <span className="mono">{formatClock(p.secondsLeft)}</span>
                </>
              ) : (
                'Getting a code…'
              )}
            </span>
          </div>
        </div>
        {p.problem && <Alert>{problems[p.problem]}</Alert>}

        <div className="label section-label">On the server, run</div>
        <Command text={`erid auth add-device ${full || '…'}`} />
        <p className="note">This screen moves on by itself once the device is added.</p>
      </div>
      <div className="screen-bottom">
        <button type="button" className="btn btn-secondary center press" onClick={() => nav('/signin')}>
          Back to sign in
        </button>
      </div>
    </main>
  );
}
