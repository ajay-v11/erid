// Home (HomeDawn, HomeMidday, HomeGolden, EveningHome, HomeNight, HomeDay1,
// the States board's empty day and error, and DesktopHome at ≥1024px).

import { useEffect, useRef, useState, type CSSProperties } from 'react';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router';
import { useQueryClient } from '@tanstack/react-query';
import {
  bengaluru, greeting as greetingFor, homePageSummary, homeSky, homeView, homeWeekPace, journalKeys, localClock, plansKeys,
  useDay, useHomeClock, usePlansToday, useSetPlansTaskDone, type HomeTaskRow, type HomeUpNext, type Schemas,
} from '@erid/core';
import { useWide } from '../../useWide';
import { Mark, Plus, Profile } from '../../ui/icons';
import { Alert, NextButton } from '../../ui/parts';
import { MainNav } from '../../ui/nav';
import { HomeSky } from './Sky';
import { Flights, boxOf, useFlights, type FlightKind } from './PaperPlane';
import { CheckGlyph } from './icons';
import { GoalGlyph } from '../plans/parts';
import { TaskSheet } from './TaskSheet';
import { QuickAddSheet } from './QuickAdd';
import { RockyPanel, useRockyOn } from '../rocky/RockyPanel';
import './home.css';

type Vars = CSSProperties & Record<`--${string}`, string>;

function useWidth<T extends HTMLElement>(fallback: number) {
  const ref = useRef<T>(null);
  const [width, setWidth] = useState(fallback);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const observer = new ResizeObserver(() => setWidth(el.getBoundingClientRect().width));
    observer.observe(el);
    setWidth(el.getBoundingClientRect().width);
    return () => observer.disconnect();
  }, []);
  return [ref, width] as const;
}

const LATER_KEY = 'erid.home.evening-later';

export function Home() {
  const { id } = useParams();
  const [params, setParams] = useSearchParams();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const query = usePlansToday();
  const now = useHomeClock();
  const wide = useWide();
  const [frame, width] = useWidth<HTMLDivElement>(wide ? 1368 : 390);
  const { flights, launch } = useFlights();
  const rockyOn = useRockyOn();
  const setDone = useSetPlansTaskDone();
  const [later, setLater] = useState(() => localStorage.getItem(LATER_KEY) ?? '');
  const adding = params.has('add');
  const openAdd = () => setParams({ add: '1' });
  const closeAdd = () => setParams({}, { replace: true });

  const data = query.data;
  const view = data ? homeView(data, now) : undefined;
  // The owner-local date the journal and the rollover follow.
  const localDay = data ? localClock(now, data.timezone).date : undefined;

  // At local midnight, fetch the new day and its journal page.
  const lastDay = useRef<string | undefined>(undefined);
  useEffect(() => {
    if (!localDay) return;
    const previous = lastDay.current;
    lastDay.current = localDay;
    if (previous === undefined || previous === localDay) return;
    void qc.invalidateQueries({ queryKey: plansKeys.today });
    void qc.invalidateQueries({ queryKey: journalKeys.day(localDay) });
  }, [localDay, qc]);

  // The task sheet closes back where it was opened, else Home.
  function closeTask() {
    const index = (window.history.state as { idx?: number } | null)?.idx ?? 0;
    if (index > 0) navigate(-1);
    else navigate('/', { replace: true });
  }

  function toggle(row: HomeTaskRow, li: HTMLLIElement) {
    if (!row.done) {
      const section = li.closest('section');
      const kind: FlightKind = wide ? 'desk' : li.classList.contains('compact') ? 'row-compact' : 'row';
      if (section) {
        const s = boxOf(section, 1), r = boxOf(li);
        launch(kind, { left: s.left, width: s.width, top: r.top, height: r.height }, <Ghost row={row} compact={kind === 'row-compact'} />);
      }
    }
    setDone.mutate({ id: row.id, done: !row.done });
  }

  // Without data yet, the sky and greeting still follow the clock.
  const fallbackSky = homeSky([], [], now, bengaluru);
  const sky = view?.sky ?? fallbackSky;
  const greet = view?.greeting ?? greetingFor(fallbackSky.variant, localClock(now, bengaluru.timezone).minutes);
  const evening = !!view?.offerEvening;
  const snoozed = later === view?.today;

  const card = !view ? (query.isError
    ? <SyncError retry={() => void query.refetch()} />
    : <div className="panel h-next h-pending" role="status"><span className="pulse">Loading today…</span></div>)
    : view.state === 'first-run' ? <FirstRun />
    : evening ? <EveningCard snoozed={snoozed} onLater={() => { localStorage.setItem(LATER_KEY, view.today); setLater(view.today); }}
      onUndo={() => { localStorage.removeItem(LATER_KEY); setLater(''); }} />
    : view.state === 'empty' ? <OpenDay part={view.openPart} onAdd={openAdd} />
    : <UpNext next={view.upNext} wide={wide} />;

  const list = view && view.rows.length > 0 && (
    <>
      <div className="h-list-head"><span className="label">Today</span><span className="mono">{view.done} / {view.total}</span></div>
      <TaskList rows={view.rows} compact={evening && !wide} onToggle={toggle} />
      {setDone.isError && <Alert>Couldn't save that change. Check the connection and try again.</Alert>}
      <button type="button" className="h-add-task press" onClick={openAdd}><Plus />Add a task</button>
    </>
  );
  const addAfterEvening = evening && view?.rows.length === 0 && (
    <button type="button" className="h-add-task press" onClick={openAdd}><Plus />Add a task</button>
  );
  const page = data && localDay && view?.state !== 'first-run' && <PageCard day={localDay} />;

  const hero = (
    <>
      <h1 className="h-greet"><strong>{greet.lead}</strong> {greet.rest}</h1>
      <p className="h-sub">{view?.sub ?? ' '}</p>
      <div className="h-hero">
        {view && <><span className="h-hero-num">{view.hero.num}</span>{view.hero.unit && <span className="h-hero-unit">{view.hero.unit}</span>}</>}
      </div>
    </>
  );

  const sheets = <>
    {id ? <TaskSheet key={id} id={Number(id)} onClose={closeTask} />
      : adding && data && <QuickAddSheet data={data} now={now} onClose={closeAdd} />}
    <Flights flights={flights} />
  </>;

  if (wide) {
    return (
      <main className="h-desk" ref={frame}>
        <HomeSky sky={sky} width={width} wide />
        <header className="h-desk-head">
          <span className="mono">{view?.desktopLine ?? ''}</span>
        </header>
        <div className="h-desk-grid">
          <div className="h-desk-left">
            {hero}
            <div className="h-card-slot">{card}</div>
            {list}
            {addAfterEvening}
            {page}
            {/* With Rocky on, the panel takes the right column and the week pace moves here. */}
            {rockyOn && data && view && view.state !== 'first-run' && <div className="h-week-below"><WeekPanel data={data} /></div>}
          </div>
          <aside className="h-desk-right">
            {rockyOn ? <RockyPanel timezone={data?.timezone} />
              : data && view && view.state !== 'first-run' && <WeekPanel data={data} />}
          </aside>
        </div>
        {sheets}
      </main>
    );
  }

  return (
    <main className={`h-screen${view?.state === 'first-run' ? ' h-first' : ''}`} ref={frame}>
      <div className="h-scroll">
        <HomeSky sky={sky} width={width} wide={false} first={view?.state === 'first-run'} />
        <div className="h-content">
          <header className="h-head">
            <Mark />
            <Link className="h-icon" to="/settings/devices" aria-label="Profile and settings: Devices and sign-in"><Profile /></Link>
          </header>
          {hero}
          <div className="h-card-slot">{card}</div>
          {list}
          {addAfterEvening}
          {page}
        </div>
      </div>
      <MainNav current="today" />
      {sheets}
    </main>
  );
}

function Ghost({ row, compact }: { row: HomeTaskRow; compact: boolean }) {
  return <>
    <span className="h-check on"><CheckGlyph size={compact ? 11 : 12} /></span>
    <span className="h-row-main">
      <span className="h-row-title">{row.title}</span>
      {!compact && <span className="h-row-meta">{row.meta}</span>}
    </span>
    <span className="mono h-row-time">{row.time}</span>
  </>;
}

function TaskList({ rows, compact, onToggle }: { rows: HomeTaskRow[]; compact: boolean; onToggle: (row: HomeTaskRow, li: HTMLLIElement) => void }) {
  return (
    <section className={`h-list${compact ? ' compact' : ''}`} aria-label={compact ? 'Today so far' : "Today's tasks"}>
      <ul>
        {rows.map((row) => (
          <li key={row.id} data-task-id={row.id} className={`${compact ? 'compact' : ''}${row.done ? ' done' : ''}${row.skipped ? ' skipped' : ''}`}>
            <button type="button" className="h-check-btn" aria-label={row.toggleLabel} aria-pressed={row.done}
              onClick={(e) => onToggle(row, e.currentTarget.closest('li')!)}>
              <span className={`h-check${row.done ? ' on' : ''}`}>{row.done && <CheckGlyph size={compact ? 11 : 12} />}</span>
            </button>
            <Link to={`/task/${row.id}`} className="h-row-link">
              <span className="h-row-main">
                <span className="h-row-title">{row.title}</span>
                {!compact && row.meta && <span className="h-row-meta"><span className="h-dot" style={{ '--c': row.tint.dark, '--cl': row.tint.light } as Vars} />{row.meta}</span>}
              </span>
              <span className="mono h-row-time">{row.time}</span>
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}

function UpNext({ next, wide }: { next: HomeUpNext; wide: boolean }) {
  const body = <>
    <span className="h-tile" style={{ color: next.tint.tile }}><GoalGlyph icon={next.icon} /></span>
    <span className="h-next-main">
      <span className="h-next-title">{next.title}</span>
      <span className="h-next-meta">{next.meta}</span>
    </span>
    <span className="mono h-next-time">{wide && next.id ? `${next.time} · ${next.inLabel}` : next.time}</span>
  </>;
  return next.id
    ? <Link to={`/task/${next.id}`} className="h-next" aria-label={`${next.title}. ${next.meta}. ${next.time}`}>{body}</Link>
    : <section className="h-next" aria-label="Up next">{body}</section>;
}

function EveningCard({ snoozed, onLater, onUndo }: { snoozed: boolean; onLater: () => void; onUndo: () => void }) {
  return (
    <section className="h-card h-evening" aria-label="Plan tomorrow">
      <span className="label">Tonight · about 30 seconds</span>
      <h2 className="h-card-title"><strong>Plan</strong> tomorrow</h2>
      {snoozed ? (
        <div className="h-evening-snoozed" role="status">
          <span>Okay. I'll nudge you at 9:15p.</span>
          <button type="button" className="h-later press" onClick={onUndo}>Undo</button>
        </div>
      ) : (
        <div className="h-evening-actions">
          <Link to="/rituals/evening" className="btn btn-primary split press">Start<ChevronGlyph /></Link>
          <button type="button" className="h-later press" onClick={onLater}>Later</button>
        </div>
      )}
    </section>
  );
}

/** Today's journal page, honestly: written so far, still blank, or unreachable. */
function PageCard({ day }: { day: string }) {
  const page = useDay(day);
  const summary = homePageSummary(page.data);
  const line = page.isError ? "Couldn't load today's page." : summary?.line ?? "Reading today's page…";
  return (
    <Link to="/journal" className="h-card h-page press" aria-label="Today's page in the Journal">
      <span className="label">Journal</span>
      <h2 className="h-card-title"><strong>Today's</strong> page</h2>
      <p className={page.isError ? 'h-page-error' : undefined}>{line}</p>
    </Link>
  );
}

const ChevronGlyph = () => (
  <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M9 5l7 7-7 7" /></svg>
);

function OpenDay({ part, onAdd }: { part: string; onAdd: () => void }) {
  const words = part.split(' ');
  const lead = words.slice(0, 2).join(' '), rest = words.slice(2).join(' ');
  return (
    <section className="h-card h-open" aria-label={part}>
      <h2 className="h-card-title"><strong>{lead}</strong> {rest}</h2>
      <p>Nothing is planned for today.</p>
      <button type="button" className="btn btn-primary center press" onClick={onAdd}>Add a task</button>
    </section>
  );
}

function FirstRun() {
  return (
    <section className="h-card h-open" aria-label="Start with your goals">
      <h2 className="h-card-title"><strong>Start</strong> with your goals</h2>
      <p>Pick one to three. You can change them any time.</p>
      <Link to="/welcome/goals" className="btn btn-primary split press">Choose goals<ChevronGlyph /></Link>
    </section>
  );
}

function SyncError({ retry }: { retry: () => void }) {
  return (
    <section className="h-card h-open" role="alert" aria-label="Couldn't sync">
      <h2 className="h-card-title"><strong>Couldn't</strong> sync</h2>
      <p>We couldn't reach the server, so today may be out of date. Nothing is lost, your changes are safe on this phone.</p>
      <NextButton label="Retry" onClick={retry} />
    </section>
  );
}

function WeekPanel({ data }: { data: Schemas['PlansToday'] }) {
  const pace = homeWeekPace(data.week, data.goals, data.day.day);
  return (
    <section className="h-week" aria-label="Week pace">
      <div className="h-week-head"><span className="label">{pace.label}</span><span className="mono">{pace.dayOf}</span></div>
      {pace.rows.length === 0 ? (
        <p className="h-week-empty">No targets for this week yet. <Link to={`/rituals/week-plan/${data.week.week}`}>Plan the week</Link></p>
      ) : (
        <ul>
          {pace.rows.map((row, i) => (
            <li key={i}>
              <div className="h-week-row">
                <span><span className="h-dot" style={{ '--c': row.tint.dark, '--cl': row.tint.light } as Vars} />{row.title}</span>
                <span className="mono">{row.value}</span>
              </div>
              <div className="h-bar" aria-hidden="true">
                <div className="h-bar-fill" style={{ width: `${row.percent}%`, '--c': row.tint.dark, '--cl': row.tint.light } as Vars} />
                <div className="h-bar-tick" style={{ left: `${pace.tick}%` }} />
              </div>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
