import { useEffect, useRef, useState } from 'react';
import { Link } from 'react-router';
import { firstOfJournalMonth, formatJournalDate, journalWordCount, useDay, useJournalDays, useJournalToday } from '@erid/core';
import { ChevronRight, Mark, Pen, Profile } from '../../ui/icons';
import { NextButton } from '../../ui/parts';
import { JournalFrame, JournalMarkdown, JournalPending, Moments, MoodCard } from './parts';
import { MomentSheet } from './MomentSheet';
import { JournalRitual } from './Ritual';

function LivingSky() {
  return <div className="j-sky" aria-hidden="true">
    <span className="j-cloud j-wisp" />
    <span className="j-cloud j-cumulus" />
    <span className="j-cloud j-cumulus-low" />
    <span className="j-flyer" />
  </div>;
}

export function JournalToday() {
  const { today, greeting } = useJournalToday();
  return <TodayPage key={today} today={today} greeting={greeting} />;
}

function TodayPage({ today, greeting }: { today: string; greeting: string }) {
  const query = useDay(today);
  const month = useJournalDays(firstOfJournalMonth(today), today);
  const [screen, setScreen] = useState<'mood' | 'ritual' | 'moment'>();
  const moodOpener = useRef<HTMLButtonElement>(null);
  const ritualOpener = useRef<HTMLButtonElement>(null);
  const previousScreen = useRef<typeof screen>(undefined);
  useEffect(() => {
    if (!screen && previousScreen.current === 'mood') moodOpener.current?.focus();
    if (!screen && previousScreen.current === 'ritual') ritualOpener.current?.focus();
    previousScreen.current = screen;
  }, [screen]);
  const day = query.data;
  const evening = greeting === 'evening';
  const close = () => setScreen(undefined);
  if (day && (screen === 'mood' || screen === 'ritual')) {
    return <JournalRitual day={day} standalone={screen === 'mood'} onClose={close} />;
  }

  return (
    <JournalFrame current="today">
      <div className="j-scroll j-today">
        <LivingSky />
        <div className="j-today-content">
          <header className="j-today-head">
            <Mark />
            <Link className="j-icon" to="/settings/devices" aria-label="Profile and settings: Devices and sign-in"><Profile /></Link>
          </header>
          <h1><strong>Good</strong> {greeting}</h1>
          <p className="j-today-date">{formatJournalDate(today, { weekday: 'long', day: 'numeric', month: 'long' }).replace(',', '')}</p>
          {day ? <>
            {evening && <section className="panel j-tonight" aria-label="Close the day">
              <div className="label">Tonight · about 30 seconds</div>
              <h2 className="j-h2"><strong>Close</strong> the day</h2>
              <p>Your mood, one line, and you are done.</p>
              <NextButton label="Start" buttonRef={ritualOpener} onClick={() => setScreen('ritual')} />
            </section>}
            <section className={`panel j-today-entry${evening ? ' after-ritual' : ''}`} aria-label="Today's page">
              <div className="j-section-head">
                <span className="label">Today's page</span>
                {day.entry && <span className="mono j-meta">{journalWordCount(day.entry.text)} words</span>}
              </div>
              {day.entry ? <Link className="j-entry-link" to={`/day/${today}`} aria-label="Read today’s page"><JournalMarkdown text={day.entry.text} preview /></Link>
                : <p className="j-empty-preview">Nothing here yet. A line about how the morning feels is plenty.</p>}
              <Link to={`/day/${today}?write`} className={`btn center press ${day.entry ? 'btn-secondary' : 'btn-primary'}`}>
                <Pen size={18} />{day.entry ? 'Keep writing' : 'Write'}
              </Link>
            </section>
            <MoodCard mood={day.mood} today buttonRef={moodOpener} onOpen={() => setScreen('mood')} />
            <Moments day={day} compact onAdd={() => setScreen('moment')} />
          </> : <div className="j-today-entry"><JournalPending error={query.isError} label="today’s page" retry={() => void query.refetch()} /></div>}
          <Link to="/days" className="j-all-days press">All days<span>
            {month.data && <span className="mono j-meta">{month.data.length} this month</span>}<ChevronRight size={18} />
          </span></Link>
        </div>
      </div>
      {day && screen === 'moment' && <MomentSheet day={day} onClose={close} />}
    </JournalFrame>
  );
}
