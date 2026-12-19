import { useEffect, useRef, type ReactNode } from 'react';
import { formatJournalDate, journalMoods, useJournalRitual, type Schemas } from '@erid/core';
import { ChevronLeft, Close } from '../../ui/icons';
import { Alert, NextButton, Title } from '../../ui/parts';
import { JournalFrame, JournalMarkdown, Moments } from './parts';

const marks = [[25, 180], [68.9, 73.9], [175, 30], [281.1, 73.9], [325, 180]] as const;
const tags = ['Tired', 'Proud', 'Restless', 'Calm'];

export function MoodDial({ value, onChange }: { value: number; onChange: (value: number) => void }) {
  const mood = journalMoods[value];
  return (
    <div className="j-dial" role="group" aria-label="Mood dial">
      <svg viewBox="0 0 350 226" aria-hidden="true">
        <path d="M25 180A150 150 0 0 1 325 180" fill="none" stroke="var(--track)" strokeWidth="4" strokeLinecap="round" />
        <path className="j-dial-progress" d="M25 180A150 150 0 0 1 325 180" pathLength="100" fill="none" stroke="var(--ink)" strokeWidth="4"
          strokeLinecap="round" strokeDasharray={`${Math.max(0.01, value * 25)} 100`} />
      </svg>
      {marks.map(([x, y], index) => (
        <button key={index} type="button" aria-label={journalMoods[index]?.word} aria-pressed={index === value}
          style={{ left: `${x / 3.5}%`, top: `${y / 2.26}%` }} onClick={() => onChange(index)}><span /></button>
      ))}
      <div className="j-dial-copy" aria-live="polite">
        <div className="mono j-meta">0{value + 1} / 05</div>
        <div className="j-dial-word">{mood?.word}</div>
        <div className="j-dial-caption">{mood?.caption}</div>
      </div>
      <span className="label j-dial-low">Heavy</span><span className="label j-dial-high">Bright</span>
    </div>
  );
}

function RitualStep({ step, canClose, onBack, children, action }: {
  step: number; canClose: boolean; onBack: () => void; children: ReactNode; action: ReactNode;
}) {
  return (
    <JournalFrame>
      <div className="j-ritual">
        <header className="j-ritual-head">
          <button type="button" className="j-icon" aria-label={canClose ? 'Close' : 'Back'} onClick={onBack}>
            {canClose ? <Close size={24} /> : <ChevronLeft />}
          </button>
          <span className="mono j-meta">{step} of 3</span>
        </header>
        <div className="j-progress" aria-hidden="true">{[1, 2, 3].map((i) => <span key={i} className={i <= step ? 'on' : ''} />)}</div>
        <div className="j-ritual-content">{children}</div>
        <div className="j-ritual-action">{action}</div>
      </div>
    </JournalFrame>
  );
}

export function JournalRitual({ day, standalone, onClose }: { day: Schemas['JournalDay']; standalone?: boolean; onClose: () => void }) {
  const ritual = useJournalRitual(day, !!standalone, onClose);
  const { step } = ritual;
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => { heading.current?.focus(); }, [step]);

  const notePanel = (
    <section className="panel j-mood-note">
      <div className="j-section-head"><label htmlFor="mood-note">Anything on your mind?</label><span className="label">Optional</span></div>
      <textarea id="mood-note" value={ritual.note} maxLength={500} onChange={(event) => ritual.setNote(event.target.value)} placeholder="A line is plenty. I'll read it." />
      <div className="j-chips">
        {tags.map((tag) => <button type="button" key={tag} aria-pressed={ritual.tags.includes(tag)} onClick={() => ritual.toggleTag(tag)}>{tag}</button>)}
      </div>
      <p className="j-caption">I read this, and it stays between us.</p>
      {ritual.tooLong && <Alert>Keep the note and tags to 500 characters.</Alert>}
    </section>
  );

  const label = ritual.busy ? 'Saving…' : step === 1 ? 'Continue to mood' : standalone ? 'Save mood' : step === 2 ? 'Continue' : 'Done';
  return (
    <RitualStep step={step} canClose={!!standalone || step === 1} onBack={ritual.back}
      action={<NextButton label={label} busy={ritual.busy} disabled={ritual.tooLong && (!!standalone || step === 3)} onClick={() => void ritual.proceed()} />}>
      {step === 1 && <>
        <Title headingRef={heading} lead="How was" rest="today?" />
        <p className="sub">{formatJournalDate(day.day, { weekday: 'short', day: 'numeric', month: 'short' })} · here’s the day, as it happened.</p>
        {day.entry && <div className="panel j-ritual-entry"><span className="label">Today’s page</span><JournalMarkdown text={day.entry.text} preview /></div>}
        <Moments day={day} />
      </>}
      {step === 2 && <>
        <Title headingRef={heading} lead="How are you," rest="really?" />
        <p className="sub">Tap a mark on the dial.</p>
        <MoodDial value={ritual.mood} onChange={ritual.setMood} />
        {standalone && notePanel}
      </>}
      {step === 3 && <><Title headingRef={heading} lead="One line" rest="about today." />{notePanel}</>}
      {ritual.failed && <Alert>Couldn’t save the mood. Try again.</Alert>}
    </RitualStep>
  );
}
