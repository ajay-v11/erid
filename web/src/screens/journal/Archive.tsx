import { useRef, type ReactNode } from 'react';
import { Link, useSearchParams } from 'react-router';
import {
  formatJournalDate, groupJournalMonths, journalDayCount, journalMomentCount,
  journalMoods, useJournalCalendar, useJournalDays, useJournalSearch, useJournalSearchInput, useJournalToday,
  type Schemas,
} from '@erid/core';
import { ChevronLeft, ChevronRight, Clock, Close, Search } from '../../ui/icons';
import { Title } from '../../ui/parts';
import { JournalFrame, JournalPending } from './parts';

type Summary = Schemas['JournalDaySummary'];

function MoodDot({ value, empty = false }: { value?: number; empty?: boolean }) {
  return <span aria-hidden="true" className={`j-mood-dot${value === undefined ? empty ? ' clear' : ' hollow' : ` mood-${value}`}`} />;
}

function DateLine({ date, today, summary, detail }: { date: string; today?: string; summary?: Summary; detail?: boolean }) {
  return <span className="j-date-line">
    <MoodDot value={summary?.mood?.value} />
    <span className="mono">{formatJournalDate(date, { day: '2-digit', month: 'short' }).toUpperCase()}</span>
    <span className="mono j-meta">{formatJournalDate(date, { weekday: 'short' }).toUpperCase()}</span>
    {date === today && <span className="j-is-today">Today</span>}
    <span className="j-spacer" />
    {detail
      ? <span className="j-caption">{summary?.mood ? journalMoods[summary.mood.value]?.word : 'no mood'}</span>
      : !!summary?.moment_count && <span className="mono j-meta">{journalMomentCount(summary.moment_count)}</span>}
  </span>;
}

function MonthGroups<T extends { day: string }>({ days, today, children }: { days: T[]; today: string; children: (day: T) => ReactNode }) {
  return groupJournalMonths(days).map(([month, group]) => (
    <section key={month} aria-label={`${formatJournalDate(month, { month: 'long' })} days`}>
      <header className="j-group-head"><span className="label">{formatJournalDate(month, {
        month: 'short', year: today.slice(0, 4) === month.slice(0, 4) ? undefined : 'numeric',
      })}</span>
        <span className="mono j-meta">{journalDayCount(group.length)}</span></header>
      <div className="panel j-archive-rows">{group.map(children)}</div>
    </section>
  ));
}

function DaySnippet({ day }: { day: Summary }) {
  return <span className={`j-day-snippet${day.has_entry ? '' : ' unwritten'}`}>
    {day.has_entry ? day.snippet : day.moment_count ? 'No entry, just a moment.' : 'No entry, just a mood.'}
  </span>;
}

function Calendar({ days, today }: { days: Summary[]; today: string }) {
  const { month, previous, next, count, selected, setPicked, showMonth, cells } = useJournalCalendar(days, today);
  return (
    <section aria-label="Calendar">
      <header className="j-month-head">
        <div>
          <button type="button" className="j-icon" aria-label="Previous month" disabled={!previous} onClick={() => showMonth(previous)}><ChevronLeft /></button>
          <span>{formatJournalDate(month, { month: 'long', year: 'numeric' })}</span>
          <button type="button" className="j-icon" aria-label="Next month" disabled={!next} onClick={() => showMonth(next)}><ChevronRight size={24} /></button>
        </div>
        <span className="mono j-meta">{journalDayCount(count)}</span>
      </header>
      <div className="j-weekhead" aria-hidden="true">{['M', 'T', 'W', 'T', 'F', 'S', 'S'].map((d, index) => <span key={index}>{d}</span>)}</div>
      <div className="j-calendar-grid">
        {cells.map(({ date, summary: day }, index) => {
          if (!date) return <span key={index} />;
          const mood = day?.mood ? journalMoods[day.mood.value]?.word : 'no mood';
          return <button key={date} type="button" data-today={date === today} data-future={date > today}
            aria-pressed={selected?.day === date} disabled={!day} onClick={() => setPicked(date)}
            aria-label={`${formatJournalDate(date, { day: 'numeric', month: 'long' })}, ${day ? mood : 'nothing written'}${date === today ? ', today' : ''}`}>
            {Number(date.slice(-2))}<MoodDot value={day?.mood?.value} empty={!day} />
          </button>;
        })}
      </div>
      <div className="j-legend">
        {journalMoods.map(({ word }, index) => <span key={word}><MoodDot value={index} />{word}</span>)}
      </div>
      {selected ? <div className="panel j-calendar-preview">
        <DateLine date={selected.day} summary={selected} detail />
        <DaySnippet day={selected} />
        <div className="j-calendar-open"><span className="mono j-meta">{selected.moment_count ? journalMomentCount(selected.moment_count) : ''}</span>
          <Link to={`/day/${selected.day}`}>Open day<ChevronRight size={16} /></Link></div>
      </div> : <p className="j-archive-quiet">Nothing written this month yet.</p>}
    </section>
  );
}

export function JournalDays() {
  const { today } = useJournalToday();
  const archive = useJournalDays('0001-01-01', today);
  const [params, setParams] = useSearchParams();
  const calendar = params.get('view') === 'calendar';
  const scroll = useRef<HTMLDivElement>(null);
  return (
    <JournalFrame current="memories">
      <div className="j-archive-head">
        <header className="j-archive-back">
          <Link className="j-icon j-back" to="/journal" aria-label="Back to Today"><ChevronLeft /></Link>
          {archive.data && <span className="mono j-meta">{journalDayCount(archive.data.length)}</span>}
        </header>
        <Title lead="Your" rest="days" />
        <Link className="j-search-link" to="/search"><Search />Search entries and moments</Link>
        <div className="j-switch" aria-label="View" role="group">
          {['List', 'Calendar'].map((view) => <button key={view} type="button" aria-pressed={(view === 'Calendar') === calendar}
            onClick={() => { scroll.current?.scrollTo(0, 0); setParams(view === 'Calendar' ? { view: 'calendar' } : {}, { replace: true }); }}>{view}</button>)}
        </div>
      </div>
      <div className="j-scroll j-archive-scroll" ref={scroll}>
        {!archive.data ? <JournalPending error={archive.isError} label="your days" retry={() => void archive.refetch()} />
          : calendar ? <Calendar days={archive.data} today={today} /> : <>
            <MonthGroups days={archive.data} today={today}>{(day) => <Link key={day.day} className="j-archive-row press" to={`/day/${day.day}`}>
              <DateLine date={day.day} today={today} summary={day} /><DaySnippet day={day} />
            </Link>}</MonthGroups>
            <p className="j-archive-quiet">Days with nothing written are left out.</p>
          </>}
      </div>
    </JournalFrame>
  );
}

export function JournalSearch() {
  const { today } = useJournalToday();
  const search = useJournalSearchInput();
  const result = useJournalSearch(search.query);
  const archive = useJournalDays('0001-01-01', today);
  const summaries = new Map(archive.data?.map((day) => [day.day, day]));
  const field = useRef<HTMLInputElement>(null);
  const hits = result.data;
  function remember() {
    if (!search.pending && hits) search.remember(search.query, hits.length);
  }
  function choose(query: string) {
    search.setInput(query);
    field.current?.focus();
  }
  return (
    <JournalFrame current="memories">
      <div className="j-search-head">
        <form role="search" onSubmit={(event) => { event.preventDefault(); remember(); field.current?.blur(); }}>
          <div className="j-search-field">
            <Search />
            <input ref={field} autoFocus type="text" enterKeyHint="search" aria-label="Search entries and moments"
              placeholder="Search entries and moments" maxLength={200} value={search.input} onChange={(event) => search.setInput(event.target.value)} />
            {search.input && <button type="button" className="j-icon" aria-label="Clear search" onClick={() => { remember(); choose(''); }}><Close size={16} /></button>}
          </div>
          <Link to="/days" onClick={remember}>Cancel</Link>
        </form>
      </div>
      <div className="j-scroll j-archive-scroll">
        {search.pending || (search.query && !hits) ? <JournalPending error={!search.pending && result.isError} label="search results" retry={() => void result.refetch()} />
          : search.query && hits ? hits.length ? <>
            <header className="j-results-head"><span className="mono">{journalDayCount(hits.length)}</span><span className="mono">newest first</span></header>
            <MonthGroups days={hits} today={today}>{(hit) => <Link key={hit.day} className="j-archive-row press" to={`/day/${hit.day}`} onClick={remember}>
              <DateLine date={hit.day} today={today} summary={summaries.get(hit.day)} />
              <span className="j-hit">{hit.snippet.map((part, index) => part.highlighted ? <mark key={index}>{part.text}</mark> : part.text)}</span>
            </Link>}</MonthGroups>
          </> : <div className="j-no-results">
            <span className="mono j-meta">0 days</span>
            <h1 className="j-h2"><strong>Nothing</strong> about that yet</h1>
            <p>No entries or moments mention “{search.query}”.</p>
            {search.suggestion && <button className="j-outline press" onClick={() => choose(search.suggestion)}>Search “{search.suggestion}” only</button>}
          </div> : search.recent.length ? <>
            <header className="j-group-head"><span className="label">Recent</span>
              <button type="button" className="j-text-button" onClick={search.clearRecent}>Clear</button></header>
            <div className="panel j-archive-rows">
              {search.recent.map(({ query, count }) => <button key={query} type="button" className="j-recent press" onClick={() => choose(query)}>
                <Clock /><span>{query}</span><span className="mono j-meta">{journalDayCount(count)}</span>
              </button>)}
            </div>
            <p className="j-search-help">Search reads your entries and your moments. Words only, nothing fancy.</p>
          </> : <p className="j-archive-quiet j-no-recent">Nothing searched lately.</p>}
      </div>
    </JournalFrame>
  );
}
