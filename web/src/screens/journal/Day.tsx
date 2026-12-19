import { useEffect, useRef, useState } from 'react';
import { Link, useBlocker, useParams, useSearchParams } from 'react-router';
import {
  addJournalDays, formatJournalDate, formatJournalSelection, isJournalDay,
  useDay, useJournalEntryEditor, useJournalToday, type Schemas,
} from '@erid/core';
import { BulletList, ChevronLeft, ChevronRight, Pen } from '../../ui/icons';
import { Alert, Title } from '../../ui/parts';
import { JournalFrame, JournalMarkdown, JournalPending, Moments, MoodCard } from './parts';
import { MomentSheet } from './MomentSheet';
import { JournalRitual } from './Ritual';

export function JournalDay() {
  const { date } = useParams();
  if (!date || !isJournalDay(date)) {
    return <JournalFrame current="today"><div className="j-scroll j-page-padding">
      <Alert>That’s not a journal date.</Alert><Link className="j-outline" to="/journal">Back to Today</Link>
    </div></JournalFrame>;
  }
  return <DayPage key={date} date={date} />;
}

function DayPage({ date }: { date: string }) {
  const query = useDay(date);
  return query.data ? <DayDetail day={query.data} />
    : <JournalFrame current="today"><div className="j-scroll j-page-padding">
      <Link className="j-icon j-back" to="/journal" aria-label="Back to Today"><ChevronLeft /></Link>
      <JournalPending error={query.isError} label="the day" retry={() => void query.refetch()} />
    </div></JournalFrame>;
}

function DayDetail({ day }: { day: Schemas['JournalDay'] }) {
  const [params, setParams] = useSearchParams();
  const { today } = useJournalToday();
  const editor = useJournalEntryEditor(day.day, day.timezone, day.entry);
  const dirty = editor.status === 'saving' || editor.status === 'failed';
  const writing = params.has('write') || dirty;
  const blocker = useBlocker(dirty);
  const [sheet, setSheet] = useState<'moment' | 'mood'>();
  const moodOpener = useRef<HTMLButtonElement>(null);
  const restoreMoodFocus = useRef(false);
  const textarea = useRef<HTMLTextAreaElement>(null);
  const scroll = useRef<HTMLDivElement>(null);
  const previous = day.day > '0001-01-01' ? `/day/${addJournalDays(day.day, -1)}` : undefined;
  const next = day.day < today ? `/day/${addJournalDays(day.day, 1)}` : undefined;
  const { finish, flush } = editor;

  useEffect(() => {
    if (blocker.state !== 'blocked') return;
    let current = true;
    void finish().then((saved) => {
      if (!current) return;
      if (saved) blocker.proceed();
      else {
        blocker.reset();
        setSheet(undefined);
      }
    });
    return () => { current = false; };
  }, [blocker, finish]);

  useEffect(() => {
    if (sheet || !restoreMoodFocus.current) return;
    restoreMoodFocus.current = false;
    moodOpener.current?.focus();
  }, [sheet]);

  useEffect(() => {
    if (!dirty) return;
    const saveWhenHidden = () => { if (document.hidden) void flush().catch(() => {}); };
    const warn = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = '';
    };
    document.addEventListener('visibilitychange', saveWhenHidden);
    window.addEventListener('beforeunload', warn);
    return () => {
      document.removeEventListener('visibilitychange', saveWhenHidden);
      window.removeEventListener('beforeunload', warn);
    };
  }, [dirty, flush]);

  function startEditing() {
    scroll.current?.scrollTo(0, 0);
    setParams('write', { replace: true });
  }

  function format(kind: 'bold' | 'italic' | 'list') {
    const field = textarea.current;
    if (!field) return;
    const result = formatJournalSelection(field.value, field.selectionStart, field.selectionEnd, kind);
    void editor.change(result.text);
    field.value = result.text;
    field.focus();
    field.setSelectionRange(result.start, result.end);
  }

  if (sheet === 'mood') return <JournalRitual day={day} standalone onClose={() => setSheet(undefined)} />;
  return (
    <JournalFrame current={writing ? undefined : 'today'}>
      <header className="j-day-head">
        <div className="j-day-tools">
          <Link className="j-icon j-back" to="/journal" aria-label="Back to Today"><ChevronLeft /></Link>
          <div className="j-day-arrows">
            {previous ? <Link className="j-icon" to={previous} aria-label="Previous day"><ChevronLeft /></Link>
              : <button className="j-icon" disabled aria-label="Previous day"><ChevronLeft /></button>}
            {next ? <Link className="j-icon" to={next} aria-label="Next day"><ChevronRight size={24} /></Link>
              : <button className="j-icon" disabled aria-label="Next day"><ChevronRight size={24} /></button>}
            {!writing && <button type="button" className="j-icon" aria-label="Edit this day" onClick={startEditing}><Pen /></button>}
          </div>
        </div>
        <Title lead={formatJournalDate(day.day, { weekday: 'long' })} rest={formatJournalDate(day.day, { day: 'numeric', month: 'long' })} />
        <div className="j-save-status mono j-meta" role="status">
          {writing && editor.showSavedDot && <span className="j-saved-dot" aria-hidden="true" />}
          {writing ? editor.writeLabel : editor.readLabel}
        </div>
      </header>
      <div ref={scroll} className={`j-scroll j-day-body${writing ? ' writing' : ''}`}>
        {writing ? <>
          {editor.status === 'failed' && <Alert>Couldn’t save the entry. <button type="button" className="j-text-button" onClick={() => void finish()}>Retry</button></Alert>}
          <textarea ref={textarea} className="j-paper" aria-label="Entry for this day" autoFocus
            placeholder="Start with how the day feels." value={editor.text} onChange={(event) => void editor.change(event.target.value)} />
        </> : day.entry ? <JournalMarkdown text={day.entry.text} /> : <div className="j-empty-day">
          <p>A quiet day. Nothing was written.</p>
          <button className="j-outline press" type="button" onClick={startEditing}><Pen />Write</button>
        </div>}
        <div className={`j-day-rule${!day.entry && !writing ? ' empty' : ''}`} />
        <MoodCard mood={day.mood} buttonRef={moodOpener} onOpen={() => {
          restoreMoodFocus.current = true;
          setSheet('mood');
        }} />
        <Moments day={day} onAdd={() => setSheet('moment')} />
      </div>
      {writing && <div className="j-format" role="toolbar" aria-label="Formatting">
        <button type="button" className="j-icon j-bold" aria-label="Bold" onMouseDown={(event) => event.preventDefault()} onClick={() => format('bold')}>B</button>
        <button type="button" className="j-icon j-italic" aria-label="Italic" onMouseDown={(event) => event.preventDefault()} onClick={() => format('italic')}>I</button>
        <button type="button" className="j-icon" aria-label="List" onMouseDown={(event) => event.preventDefault()} onClick={() => format('list')}><BulletList /></button>
        <span className="mono j-meta">{editor.wordLabel}</span>
        <button type="button" className="j-text-button" onClick={() => setParams({}, { replace: true })}>Done</button>
      </div>}
      {sheet === 'moment' && <MomentSheet day={day} onClose={() => setSheet(undefined)} />}
    </JournalFrame>
  );
}
