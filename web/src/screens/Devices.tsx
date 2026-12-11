import { Link } from 'react-router';
import { useAddPasskey, useDevicesAndMethods, useSignOutDevice, useSignOutEverywhere, type MethodRow } from '@erid/core';
import { Alert } from '../ui/parts';
import { ChevronLeft, ChevronRight, Laptop, Phone } from '../ui/icons';

export function Devices() {
  const data = useDevicesAndMethods();
  const signOut = useSignOutDevice();
  const everywhere = useSignOutEverywhere();
  const add = useAddPasskey();

  const methodMeta = (m: MethodRow) => {
    if (m.key !== 'passkeys') return m.meta;
    if (add.waiting) return 'Touch the sensor…';
    if (add.exists) return 'This device already has one. Add the next from another device.';
    if (add.failed) return "That passkey couldn't be added. Tap to try again.";
    return m.meta;
  };

  return (
    <main className="screen">
      <div className="screen-scroll">
        <div className="topbar ruled">
          <Link to="/" aria-label="Back to settings" className="back">
            <ChevronLeft />
          </Link>
          <span className="topbar-title">Settings</span>
        </div>
        <h1 className="title">
          <span className="lead">Devices</span> <span className="rest">and sign-in</span>
        </h1>
        <p className="sub">Where Erid is open, and how you get in. New devices are added on the server with erid auth add-device.</p>

        {data.error ? <Alert>Couldn't load this. Pull to refresh or try again later.</Alert> : null}

        <div className="label section-label">Signed in</div>
        <div className="list" aria-busy={data.loading}>
          {data.devices.map((d) => (
            <div key={d.id} className="li inset">
              <div className="row">
                <span className="tile">{d.kind === 'phone' ? <Phone /> : <Laptop />}</span>
                <div className="row-main">
                  <div className="row-title">{d.name}</div>
                  <div className="row-meta">
                    {d.here && <span className="dot" aria-hidden="true" />}
                    <span>{d.meta}</span>
                  </div>
                </div>
                {d.canSignOut && (
                  <button
                    type="button"
                    className="row-action"
                    aria-label={`Sign out ${d.name}`}
                    aria-disabled={signOut.isPending}
                    onClick={() => !signOut.isPending && signOut.mutate(d.id)}
                  >
                    Sign out
                  </button>
                )}
              </div>
            </div>
          ))}
          {data.loading && <div className="row" />}
        </div>

        <div className="label section-label">Ways in</div>
        <div className="list">
          {data.methods.map((m) =>
            m.key === 'passkeys' ? (
              <button
                key={m.key}
                type="button"
                className="row-link li"
                aria-label="Add a passkey"
                onClick={() => (add.waiting ? add.cancel() : add.start())}
              >
                <div className="row">
                  <div className="row-main">
                    <div className="row-title">{m.name}</div>
                    <div className="row-meta" aria-live="polite">{methodMeta(m)}</div>
                  </div>
                  <span className="chev">
                    <ChevronRight />
                  </span>
                </div>
              </button>
            ) : (
              <div key={m.key} className="row-link li">
                <div className="row">
                  <div className="row-main">
                    <div className="row-title">{m.name}</div>
                    <div className={`row-meta${m.key === 'lost' ? '' : ''}`}>{m.meta}</div>
                  </div>
                </div>
              </div>
            ),
          )}
        </div>

        <button
          type="button"
          className="btn btn-secondary center press"
          style={{ marginTop: 32 }}
          aria-disabled={everywhere.isPending}
          onClick={() => !everywhere.isPending && everywhere.mutate()}
        >
          Sign out everywhere
        </button>
        <p className="note" style={{ textAlign: 'center' }}>
          Ends every session, this phone included. Your passkeys stay.
        </p>
      </div>
    </main>
  );
}
