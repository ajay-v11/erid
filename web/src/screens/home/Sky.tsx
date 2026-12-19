// Home's painted sky for each time of day (HomeDawn, HomeMidday, HomeGolden,
// EveningHome, HomeNight, DesktopHome): plate, clouds, one flyer, stars at
// night, and the day arc with the sun or moon and a dot per timed task.

import type { CSSProperties } from 'react';
import { arcPoint, homeArcPath, type HomeSky as Sky, type SkyVariant } from '@erid/core';

type Vars = CSSProperties & Record<`--${string}`, string>;

/** Desktop's left column: 792px at 1440 wide (32px margins, a 40px gap, the 472px week panel). */
export function deskColumn(width: number) {
  return Math.min(792, Math.max(320, width - 32 - 40 - 472 - 32));
}

/** The arc's frame inside the sky, from the boards. */
function arcBox(wide: boolean, width: number, first: boolean) {
  const left = first ? 20 : 24;
  return wide ? { left: 32, width, baseY: 336, rise: 60 } : { left, width: width - left * 2, baseY: 330, rise: 40 };
}

function Clouds({ variant, wide }: { variant: SkyVariant; wide: boolean }) {
  if (wide) {
    if (variant === 'evening') return null;
    if (variant === 'night') return <div className="h-cloud h-wisp h-cloud-night" style={{ left: 600, top: 230, width: 700, height: 240, '--d': '90s' } as Vars} />;
    const tone = variant === 'midday' ? '' : ` h-cloud-${variant}`;
    return <>
      <div className={`h-cloud h-wisp${tone}`} style={{ left: 80, top: 70, width: 700, height: 220, opacity: .7, '--d': '90s' } as Vars} />
      <div className={`h-cloud h-cumulus${tone}`} style={{ left: 760, top: 120, width: 620, height: 320, opacity: .92, '--d': '70s' } as Vars} />
      <div className={`h-cloud h-cumulus${tone}`} style={{ left: -120, top: 190, width: 520, height: 330, opacity: .8, '--d': '85s' } as Vars} />
    </>;
  }
  switch (variant) {
    case 'dawn': return <>
      <div className="h-cloud h-wisp h-cloud-dawn" style={{ left: -40, top: 90, width: 300, height: 120, opacity: .85, '--d': '70s' } as Vars} />
      <div className="h-cloud h-wisp h-cloud-dawn2" style={{ left: 170, top: 300, width: 280, height: 120, opacity: .7, '--d': '90s' } as Vars} />
    </>;
    case 'midday': return <>
      <div className="h-cloud h-wisp" style={{ left: -40, top: 80, width: 260, height: 100, opacity: .7, '--d': '80s' } as Vars} />
      <div className="h-cloud h-cumulus" style={{ left: 170, top: 250, width: 270, height: 170, opacity: .95, '--d': '60s' } as Vars} />
      <div className="h-cloud h-cumulus" style={{ left: -110, top: 310, width: 250, height: 160, opacity: .8, '--d': '75s' } as Vars} />
    </>;
    case 'golden': return <>
      <div className="h-cloud h-cumulus h-cloud-golden" style={{ left: 190, top: 220, width: 260, height: 190, opacity: .9, '--d': '65s' } as Vars} />
      <div className="h-cloud h-wisp h-cloud-golden2" style={{ left: -50, top: 120, width: 300, height: 120, opacity: .8, '--d': '85s' } as Vars} />
    </>;
    case 'night': return <div className="h-cloud h-wisp h-cloud-night" style={{ left: 150, top: 250, width: 300, height: 130, '--d': '90s' } as Vars} />;
    default: return null;
  }
}

const FIREFLIES: [number, number, number, number][] = [
  [8, 330, 0, 0], [376, 350, .9, 1.7], [12, 420, 1.8, 3.4], [372, 404, 2.7, 5.1],
  [14, 262, 3.6, 6.8], [372, 262, 4.5, 8.5], [196, 452, 5.4, 10.2], [340, 440, 6.3, 11.9],
];

/** One plane per sky: the distant Caproni by day, the prop plane at golden hour, a small jet at night. */
function Flyer({ variant, wide, width }: { variant: SkyVariant; wide: boolean; width: number }) {
  const w = `${width + 50}px`;
  if (variant === 'dawn' || variant === 'midday') {
    const style: Vars = wide ? { top: 16, width: 46, height: 15, '--f': '30s', '--w': w, '--dl': '-7s' }
      : { top: variant === 'dawn' ? 30 : 20, width: 44, height: 14, '--f': '28s', '--w': w, '--dl': variant === 'dawn' ? '-11s' : '-3s' };
    return <div className="h-far" style={style} />;
  }
  if (variant === 'golden') return <img className="h-prop" src="/img/prop-plane.webp" alt="" style={{ top: wide ? 230 : 262, '--w': `${width + 70}px` } as Vars} />;
  return (
    <div className={`h-jet${variant === 'night' ? ' h-jet-small' : ''}`} style={{ top: variant === 'night' ? 66 : 150, '--w': `${width + 40}px` } as Vars}>
      <img src="/img/night-jet.webp" alt="" />
    </div>
  );
}

function Stars({ variant, wide, width }: { variant: SkyVariant; wide: boolean; width: number }) {
  const tiles = wide ? Math.ceil(width / 390) : 1;
  return <>
    {Array.from({ length: tiles }, (_, i) => (
      <div key={i} className={`h-stars-tile${variant === 'evening' ? ' h-warm' : ''}`} style={{ left: i * 390 }}>
        <div className="h-stars" /><div className="h-stars2" />
      </div>
    ))}
    <div className="h-meteor" />
  </>;
}

export function HomeSky({ sky, width, wide, first = false }: { sky: Sky; width: number; wide: boolean; first?: boolean }) {
  const { variant } = sky;
  const box = arcBox(wide, wide ? deskColumn(width) : width, first);
  const body = arcPoint(sky.now, box);
  const dark = variant === 'evening' || variant === 'night';
  return (
    <div className={`h-sky h-sky-${variant}${wide ? ' wide' : ''}`} aria-hidden="true">
      <div className="h-plate" />
      {(variant === 'dawn' || variant === 'golden') && <div className="h-warm-glow" />}
      {dark && <Stars variant={variant} wide={wide} width={width} />}
      <Clouds variant={variant} wide={wide} />
      {variant === 'dawn' && !wide && (
        <div className="h-flock">
          {[[0, 0], [24, -10], [44, 8], [-22, 6], [-44, -6]].map(([l, t], i) => <div key={i} className="h-bird" style={{ left: l, top: t }} />)}
        </div>
      )}
      <Flyer variant={variant} wide={wide} width={width} />
      {variant === 'night' && !wide && FIREFLIES.map(([l, t, a, b], i) => (
        <div key={i} className="h-firefly" style={{ left: l, top: t, animationDelay: `-${a}s, -${b}s` }} />
      ))}
      <div className="h-sky-shade" />
      <>
        <svg className="h-arc" width="100%" height={wide ? 440 : 470}>
          <path d={homeArcPath(sky.now, 1, box)} fill="none" stroke="rgba(255,255,255,.55)" strokeWidth="2" strokeLinecap="round" strokeDasharray="0.5 8" />
          <path d={homeArcPath(0, sky.now, box)} fill="none" stroke="rgba(255,255,255,.85)" strokeWidth="2" strokeLinecap="round" />
        </svg>
        <div className={sky.body === 'moon' ? 'h-moon' : 'h-sun'} style={{ left: body.x, top: body.y }} />
        {sky.dots.map((dot) => {
          const p = arcPoint(dot.f, box);
          return <div key={dot.id} className="h-arc-dot" style={{
            left: p.x, top: p.y,
            borderColor: dot.done ? 'rgba(255,255,255,.9)' : dot.colour,
            background: dot.done ? dot.colour : 'rgba(255,255,255,.92)',
          }} />;
        })}
        <span className="mono h-arc-label" style={{ left: box.left }}>6:30a</span>
        {sky.centre && <span className="mono h-arc-label h-arc-centre" style={{ width: box.left * 2 + box.width }}>{sky.centre}</span>}
        <span className="mono h-arc-label" style={wide ? { left: box.left + box.width } : { right: box.left }}>11:30p</span>
      </>
    </div>
  );
}
