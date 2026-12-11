// The summer sky from the sign-in boards: plate, swaying grass, one glider
// on its path, and a few wind motes. Reduced motion stills all of it.

import type { CSSProperties } from 'react';

type Vars = CSSProperties & Record<`--${string}`, string>;

const PHONE_MOTES: [number, number, number, number][] = [
  [-10, 250, 7, 0], [27, 303, 8, 2], [64, 356, 9, 4], [11, 289, 10, 6], [48, 342, 7, 8], [-5, 275, 8, 10], [32, 328, 9, 12],
];
const DESK_MOTES: [number, number, number, number][] = [
  [-10, 600, 7, 0], [27, 653, 8, 2], [64, 706, 9, 4], [11, 759, 10, 6], [48, 632, 7, 8],
  [-5, 685, 8, 10], [32, 738, 9, 12], [69, 611, 10, 14], [16, 664, 7, 16], [53, 717, 8, 18],
];

function Motes({ list }: { list: [number, number, number, number][] }) {
  return (
    <>
      {list.map(([left, top, g, dl], i) => (
        <div key={i} className="mote" style={{ left, top, '--g': `${g}s`, '--dl': `-${dl}s` } as Vars} />
      ))}
    </>
  );
}

export function PhoneSky() {
  return (
    <div className="sky sky-hero" aria-hidden="true">
      <div className="sky-plate" />
      <div
        className="glider"
        style={{
          width: 80,
          height: 15,
          offsetPath: "path('M -60 128 C 30 136, 110 158, 190 170 C 250 179, 290 162, 330 150 C 370 138, 400 136, 450 142')",
          '--k': 'flyp',
          '--f': '30s',
          '--dl': '-8s',
        } as Vars}
      />
      <Motes list={PHONE_MOTES} />
      <div className="grass" style={{ left: -70, right: -70, top: 318, height: 160 }} />
    </div>
  );
}

export function DeskSky() {
  return (
    <div className="sky sky-desk" aria-hidden="true">
      <div className="sky-plate" />
      <div
        className="glider"
        style={{
          width: 192,
          height: 36,
          offsetPath: "path('M -160 520 C 40 540, 240 590, 420 612 C 520 624, 600 594, 680 574 C 780 552, 860 548, 960 556')",
          '--k': 'flyd',
          '--f': '46s',
          '--dl': '-16s',
        } as Vars}
      />
      <Motes list={DESK_MOTES} />
      <div className="grass" style={{ left: -80, right: -80, bottom: -48, height: 280 }} />
    </div>
  );
}

/** The short sky band at the top of the setup code and done screens. */
export function SkyStrip() {
  return (
    <div className="sky sky-strip" aria-hidden="true">
      <div className="sky-plate" />
    </div>
  );
}
