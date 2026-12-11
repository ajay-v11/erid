import { Fragment, type ReactNode, type Ref } from 'react';
import { Link } from 'react-router';
import { formatJournalTime, journalMoods, journalPhotoPath, parseJournalMarkdown, type JournalRun, type Schemas } from '@erid/core';
import { Book, ChevronRight, PlansIcon, Plus, RockyIcon, TodayIcon } from '../../ui/icons';
import { Alert } from '../../ui/parts';

export function JournalNav({ current }: { current: 'today' | 'memories' }) {
  return (
    <nav className="j-nav" aria-label="Main">
      <Link to="/" aria-current={current === 'today' ? 'page' : undefined}><TodayIcon />Today</Link>
      <span role="link" aria-disabled="true"><PlansIcon />Plans</span>
      <span role="link" aria-disabled="true"><RockyIcon />Rocky</span>
      <Link to="/days" aria-current={current === 'memories' ? 'page' : undefined}><Book />Memories</Link>
    </nav>
  );
}

export function JournalPending({ error, label, retry }: { error?: boolean; label: string; retry: () => void }) {
  return error ? <Alert>Couldn't load {label}. <button className="j-text-button" onClick={retry}>Try again</button></Alert>
    : <div className="panel j-placeholder" role="status"><span className="pulse">Loading {label}…</span></div>;
}

function Runs({ runs }: { runs: JournalRun[] }) {
  return runs.map(({ text, style }, index) => {
    if (style === 'boldItalic') return <strong key={index}><em>{text}</em></strong>;
    if (style === 'bold') return <strong key={index}>{text}</strong>;
    if (style === 'italic') return <em key={index}>{text}</em>;
    return <Fragment key={index}>{text}</Fragment>;
  });
}

export function JournalMarkdown({ text, preview = false }: { text: string; preview?: boolean }) {
  return (
    <article className={`j-markdown${preview ? ' j-preview' : ''}`} aria-label={preview ? 'Entry preview' : 'Entry'}>
      {parseJournalMarkdown(text).map((block, index) => {
        switch (block.kind) {
          case 'heading': {
            const Heading = (['h2', 'h3', 'h4', 'h5', 'h6', 'h6'] as const)[block.level - 1] ?? 'h6';
            return <Heading key={index}><Runs runs={block.runs} /></Heading>;
          }
          case 'list': {
            const items = block.items.map((runs, i) => <li key={i}><Runs runs={runs} /></li>);
            return block.ordered ? <ol key={index} start={block.start}>{items}</ol> : <ul key={index}>{items}</ul>;
          }
          case 'paragraph': return <p key={index}><Runs runs={block.runs} /></p>;
        }
      })}
    </article>
  );
}

export function MoodCard({ mood, today, onOpen, buttonRef }: {
  mood?: Schemas['JournalMood']; today?: boolean; onOpen: () => void; buttonRef?: Ref<HTMLButtonElement>;
}) {
  const value = mood?.value;
  const dial = journalMoods.map((_, index) => {
    const angle = Math.PI - index * Math.PI / 4;
    return { x: 32 + 26 * Math.cos(angle), y: 34 - 26 * Math.sin(angle) };
  });
  const selected = value === undefined ? undefined : dial[value];
  const name = value === undefined ? undefined : journalMoods[value];
  return (
    <button ref={buttonRef} type="button" className={`panel j-mood-card press${today ? ' j-today-mood' : ''}`} aria-label={name ? `Mood: ${name.word}. Open the mood dial` : 'Open the mood dial'} onClick={onOpen}>
      <svg width="64" height="40" viewBox="0 0 64 40" aria-hidden="true">
        <path d="M6 34A26 26 0 0 1 58 34" fill="none" stroke="var(--track)" strokeWidth="3" strokeLinecap="round" />
        {value !== undefined && <path d="M6 34A26 26 0 0 1 58 34" pathLength="100" fill="none" stroke="var(--ink)" strokeWidth="3" strokeLinecap="round" strokeDasharray={`${value * 25} 100`} />}
        {dial.map(({ x, y }, index) => <circle key={index} cx={x} cy={y} r="1.5" fill="var(--faint)" />)}
        {selected && <circle cx={selected.x} cy={selected.y} r="5" fill="var(--ink)" stroke="var(--panel)" strokeWidth="2" />}
      </svg>
      <span className="j-mood-copy">
        <span className="j-h2">
          {name && value !== undefined ? <><strong>{name.word}</strong> <span className="mono j-meta">{value + 1} / 5</span></>
            : today ? <><strong>How</strong> is today?</> : <><strong>No</strong> mood noted</>}
        </span>
        {name && <span className="j-caption">{mood?.word || name.caption}</span>}
        {!name && today && <span className="j-caption">Open the mood dial</span>}
      </span>
      {!today && !name ? <span className="j-outline j-mood-log">Set mood</span>
        : today ? <ChevronRight size={18} /> : null}
    </button>
  );
}

export function Moments({ day, compact, onAdd }: { day: Schemas['JournalDay']; compact?: boolean; onAdd?: () => void }) {
  return (
    <section className={`panel j-moments${compact ? ' compact' : ''}`} aria-label="Moments">
      <div className="j-section-head"><span className="label">Moments</span><span className="mono j-meta">{day.moments.length}</span></div>
      {day.moments.length === 0 && <p className="j-quiet">{compact ? 'No moments yet. They fill in as the day goes.' : 'No moments this day.'}</p>}
      <ul>
        {day.moments.map((moment) => (
          <li key={moment.id}>
            <div className="j-moment-line">
              <time className="mono j-meta" dateTime={new Date(moment.at * 1000).toISOString()}>{formatJournalTime(moment.at, day.timezone)}</time>
              <span>{moment.text}</span>
            </div>
            {moment.photo_id && <img className="j-moment-photo" src={journalPhotoPath(moment.photo_id)} alt="Moment photo" loading="lazy" />}
          </li>
        ))}
      </ul>
      {onAdd && <button type="button" className="j-add press" onClick={onAdd}><Plus />Add a moment</button>}
    </section>
  );
}

export function JournalFrame({ children, current }: { children: ReactNode; current?: 'today' | 'memories' }) {
  return <main className="j-screen">{children}{current && <JournalNav current={current} />}</main>;
}
