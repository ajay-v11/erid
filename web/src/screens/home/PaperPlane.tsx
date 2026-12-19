// Task done (MotionTaskDone): the row lifts, folds into a two-tone paper plane
// and flies up into the sky in 1.9s. It draws in the top layer (a manual
// popover) so it can fly out of a sheet. Reduced motion hides it (CSS).

import { useCallback, useEffect, useRef, useState, type CSSProperties, type ReactNode } from 'react';

export type FlightKind = 'row' | 'row-compact' | 'desk' | 'sheet' | 'input';

export interface Flight {
  key: number;
  kind: FlightKind;
  /** The ghost's box on screen (the element that folds). */
  left: number;
  top: number;
  width: number;
  height: number;
  content: ReactNode;
}

const FLIGHT_MS = 2000;

/** Starts a flight from an element's box; the overlay removes itself when the plane is gone. */
export function useFlights() {
  const [flights, setFlights] = useState<Flight[]>([]);
  const timer = useRef<number | undefined>(undefined);
  const serial = useRef(0);
  useEffect(() => () => clearTimeout(timer.current), []);
  const launch = useCallback((kind: FlightKind, box: { left: number; top: number; width: number; height: number }, content: ReactNode) => {
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;
    clearTimeout(timer.current);
    setFlights([{ key: ++serial.current, kind, ...box, content }]);
    timer.current = window.setTimeout(() => setFlights([]), FLIGHT_MS);
  }, []);
  return { flights, launch };
}

function PaperPlane({ flight }: { flight: Flight }) {
  // The fold's anchor sits 95px in from the ghost's left, at its middle (the boards).
  const x = flight.left + 95;
  const y = flight.top + flight.height / 2;
  return (
    <div className={`h-tw h-fly-${flight.kind}`} style={{ left: x, top: y }}>
      <div className="h-tf" style={{ width: flight.width, '--ghost-height': `${flight.height}px` } as CSSProperties}>
        <div className="h-tt">
          <div className="h-pb" />
          <div className="h-pa"><div className="h-tx">{flight.content}</div></div>
        </div>
      </div>
    </div>
  );
}

export function Flights({ flights }: { flights: Flight[] }) {
  const layer = useRef<HTMLDivElement>(null);
  const any = flights.length > 0;
  useEffect(() => {
    const el = layer.current;
    if (!el || !any) return;
    // Re-show on every flight so it sits above any sheet opened since.
    try { el.hidePopover(); } catch { /* not shown yet */ }
    el.showPopover();
    return () => { try { el.hidePopover(); } catch { /* already gone */ } };
  }, [any, flights.length]);
  if (!any) return null;
  return (
    <div ref={layer} popover="manual" className="h-flights" aria-hidden="true">
      {flights.map((f) => <PaperPlane key={f.key} flight={f} />)}
    </div>
  );
}

/** A box relative to the viewport, for launch(). */
export function boxOf(el: Element, inset = 0) {
  const r = el.getBoundingClientRect();
  return { left: r.left + inset, top: r.top, width: r.width - inset * 2, height: r.height };
}
