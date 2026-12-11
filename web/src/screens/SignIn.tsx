import { useNavigate } from 'react-router';
import { usePasskeySignIn, useThisDeviceLine } from '@erid/core';
import { useWide } from '../useWide';
import { Alert, Brand, PasskeyButton } from '../ui/parts';
import { ChevronRight, Key } from '../ui/icons';
import { DeskSky, PhoneSky } from '../ui/sky';

const FAILED = "That passkey didn't work. Try again, or use password and code.";

export function SignIn() {
  const wide = useWide();
  const nav = useNavigate();
  const pk = usePasskeySignIn();
  const line = useThisDeviceLine();

  const quote = (
    <>
      <p lang="fr" className="quote">
        Le vent se lève, il faut tenter de vivre.
      </p>
      <p className="quote-by">The wind is rising. We must try to live. · Paul Valéry</p>
    </>
  );
  const actions = (
    <div className="signin-actions">
      <PasskeyButton
        label="Sign in with passkey"
        waiting={pk.waiting}
        waitingLabel={wide ? 'Touch ID on your Mac' : 'Touch the sensor'}
        waitingAria={wide ? 'Waiting for Touch ID. Click to cancel.' : 'Waiting for your fingerprint. Tap to cancel.'}
        onStart={pk.start}
        onCancel={pk.cancel}
      />
      <button type="button" className="btn btn-secondary press" onClick={() => nav('/signin/password')}>
        <Key />
        <span className="grow">Use password and code</span>
        <ChevronRight />
      </button>
      {pk.failed && <Alert>{FAILED}</Alert>}
    </div>
  );

  if (wide) {
    return (
      <main className="desk">
        <DeskSky />
        <div className="desk-brand">
          <Brand onSky />
        </div>
        <div className="desk-panel">
          <h1 className="hero-title">
            <span className="lead">Welcome</span> <span className="rest">back.</span>
          </h1>
          {quote}
          {actions}
          <div className="desk-foot">First time on this computer? Erid shows a code to add it from the server.</div>
        </div>
      </main>
    );
  }

  return (
    <main className="screen signin-phone">
      <PhoneSky />
      <div className="screen-top">
        <Brand onSky />
      </div>
      <div className="screen-bottom">
        <h1 className="hero-title">
          <span className="lead">Welcome</span>
          <span className="rest">back.</span>
        </h1>
        {quote}
        {actions}
        <p className="mono this-device">{line}</p>
      </div>
    </main>
  );
}
