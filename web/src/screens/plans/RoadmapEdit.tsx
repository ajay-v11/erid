import { useEffect, useId, useState } from 'react';
import { useNavigate, useParams } from 'react-router';
import {
  addDraftItem, addDraftSection, draftCurrentKey, draftGroups, goalFlavour, goalUnitNoun, importPastedList, isDraftSection,
  moveDraftNode, pasteSummary, removeDraftNode, roadmapDraft, roadmapInput, setDraftWeekly, usePlansGoal,
  useReplacePlansRoadmap, type DraftGroup, type RoadmapDraft, type Schemas,
} from '@erid/core';
import { Mark } from '../../ui/icons';
import { Alert } from '../../ui/parts';
import { ArrowDown, ArrowUp, CheckIcon, CloseIcon, Dot, LockIcon, MinusIcon, Pending, PlusIcon } from './parts';

type Goal = Schemas['PlansGoal'];

export function RoadmapEditScreen() {
  const id = Number(useParams().id);
  const goal = usePlansGoal(id);
  return goal.data ? <Editor key={goal.data.id} goal={goal.data} /> : (
    <main className="j-screen p-screen"><div className="p-page"><Pending error={goal.isError} label="the roadmap" retry={() => void goal.refetch()} /></div></main>
  );
}

function Stepper({ name, value, noun, onChange }: { name: string; value: number; noun: string; onChange: (v: number) => void }) {
  return (
    <span className="p-stepper">
      <button type="button" className="press" aria-label={`Fewer ${name} ${noun} per week`} onClick={() => onChange(value - 1)}><span><MinusIcon /></span></button>
      <span className="mono p-step-value" aria-live="polite">{value}</span>
      <button type="button" className="press" aria-label={`More ${name} ${noun} per week`} onClick={() => onChange(value + 1)}><span><PlusIcon size={14} /></span></button>
    </span>
  );
}

function Editor({ goal }: { goal: Goal }) {
  const navigate = useNavigate();
  const save = useReplacePlansRoadmap(goal.id);
  const [draft, setDraft] = useState<RoadmapDraft>(() => roadmapDraft(goal));
  const [expanded, setExpanded] = useState<string | undefined>(() => draftCurrentKey(roadmapDraft(goal)));
  const [topic, setTopic] = useState('');
  const [section, setSection] = useState<string>();
  const [paste, setPaste] = useState('');
  const [imported, setImported] = useState<string>();
  const [showAllTopics, setShowAllTopics] = useState(false);
  const [showAllSections, setShowAllSections] = useState(false);
  const [lift, setLift] = useState<string>();
  const ids = { topic: useId(), section: useId(), paste: useId() };
  const sessions = goalFlavour(goal) === 'sessions';
  const noun = (n: number) => goalUnitNoun(goal, n);
  const back = `/plans/goals/${goal.id}`;

  useEffect(() => { if (lift) { const t = setTimeout(() => setLift(undefined), 900); return () => clearTimeout(t); } }, [lift]);

  const groups = draftGroups(draft);
  const sectioned = groups.some(isDraftSection);
  const doneGroups = groups.filter((g) => g.head.done);
  const openSections = groups.filter((g) => !g.head.done);
  const focus = sectioned ? openSections.find((g) => g.head.key === expanded) ?? openSections.find(isDraftSection) : undefined;
  const others = sectioned ? openSections.filter((g) => g !== focus) : [];
  const flatItems = sectioned ? [] : openSections.map((g) => g.head);
  const topics = focus ? focus.children.filter((c) => !c.done) : flatItems;
  const doneTopics = focus ? focus.children.filter((c) => c.done).length : doneGroups.length;
  const shownTopics = showAllTopics ? topics : topics.slice(0, 4);
  const shownOthers = showAllSections ? others : others.slice(0, 4);
  const result = paste.trim() ? importPastedList(draft, paste) : undefined;

  const move = (key: string, delta: -1 | 1) => { setDraft((d) => moveDraftNode(d, key, delta)); setLift(key); };
  const addTopic = () => {
    if (!topic.trim()) return;
    setDraft((d) => addDraftItem(d, topic, focus?.head.key));
    setTopic('');
  };
  const addSection = () => {
    if (!section?.trim()) return;
    setDraft((d) => addDraftSection(d, section));
    setSection(undefined);
  };
  const doImport = () => {
    if (!result || !result.added && !result.sections) return;
    setDraft(result.draft);
    setImported(result.into[0]?.title ?? (sectioned ? undefined : 'the list'));
    setPaste('');
    if (!expanded) setExpanded(draftCurrentKey(result.draft));
  };
  const onSave = () => save.mutate(roadmapInput(draft), { onSuccess: () => navigate(back, { replace: true }) });

  const titleWord = sessions ? 'split' : 'roadmap';
  const doneCount = doneGroups.length;
  const sectionRow = (g: DraftGroup, i: number) => (
    <li key={g.head.key} className={`p-ed-row${lift === g.head.key ? ' lifted' : ''}`}>
      <span className="p-ed-moves">
        <button type="button" className="press" aria-label={`Move ${g.head.title} up`} disabled={i === 0}
          onClick={() => move(g.head.key, -1)}><ArrowUp size={12} /></button>
        <button type="button" className="press" aria-label={`Move ${g.head.title} down`} disabled={i === others.length - 1}
          onClick={() => move(g.head.key, 1)}><ArrowDown size={12} /></button>
      </span>
      <button type="button" className="p-ed-name" aria-label={`Open ${g.head.title}`} onClick={() => { setExpanded(g.head.key); setShowAllTopics(false); }}>
        <span className="p-ed-title">{g.head.title}</span>
        <span className="p-ed-sub">{noun(2)} a week</span>
      </button>
      <Stepper name={g.head.title} value={g.head.weekly ?? 1} noun={noun(2)} onChange={(v) => setDraft((d) => setDraftWeekly(d, g.head.key, v))} />
    </li>
  );

  return (
    <main className="j-screen p-screen">
      <div className="p-ed-bar">
        <button type="button" className="p-ed-cancel" onClick={() => navigate(back)}>Cancel</button>
        <button type="button" className="p-ed-save press" disabled={save.isPending} onClick={onSave}>{save.isPending ? 'Saving…' : 'Save'}</button>
      </div>
      <div className="j-scroll">
        <div className="p-ed">
          <div className="label p-ed-label">Editing</div>
          <h1 className="p-title tight"><strong>{goal.name}</strong> {titleWord}</h1>
          {doneCount > 0 && (
            <div className="p-ed-lock"><LockIcon size={14} />{doneCount} {sectioned ? (doneCount === 1 ? 'section' : 'sections') : (doneCount === 1 ? 'item' : 'items')} done, locked in place</div>
          )}
          {save.isError && <Alert>Couldn't save the {titleWord}. Your changes are still here; try Save again.</Alert>}

          <div className="p-ed-head">
            <span className="label">In order</span>
            {!sessions && <button type="button" className="p-ed-add" onClick={() => setSection('')}><PlusIcon size={16} />Add section</button>}
          </div>

          <section className="p-panel p-ed-panel" aria-label={focus ? `${focus.head.title}, current section` : `${goal.name} ${titleWord}`}>
            {focus && (
              <div className="p-ed-section">
                <span className="p-ed-lockcell" aria-hidden="true">{focus.children.some((c) => c.done) ? <LockIcon /> : <Dot colour={goal.colour} />}</span>
                <span className="p-grow">
                  <span className="p-ed-title row-title"><span className="ellipsis">{focus.head.title}</span>
                    {focus.head.key === draftCurrentKey(draft) && <span className="p-pill"><Dot colour={goal.colour} />Current</span>}
                  </span>
                  <span className="p-ed-sub">{noun(2)} a week</span>
                </span>
                <Stepper name={focus.head.title} value={focus.head.weekly ?? 1} noun={noun(2)} onChange={(v) => setDraft((d) => setDraftWeekly(d, focus.head.key, v))} />
              </div>
            )}
            <div className="p-ed-upnext"><span className="label">Up next</span><span>{topics.length} to go · {doneTopics} done</span></div>
            <ul className="p-ed-topics">
              {shownTopics.map((t, i) => (
                <li key={t.key} className={`p-ed-topic${lift === t.key ? ' lifted' : ''}`}>
                  <span className="p-ed-moves">
                    <button type="button" className="press" aria-label={`Move ${t.title} up`} disabled={i === 0}
                      onClick={() => move(t.key, -1)}><ArrowUp size={12} /></button>
                    <button type="button" className="press" aria-label={`Move ${t.title} down`} disabled={i === topics.length - 1}
                      onClick={() => move(t.key, 1)}><ArrowDown size={12} /></button>
                  </span>
                  <span className="p-ed-title p-grow">{t.title}</span>
                  {t.units ? <span className="mono p-li-side">{t.units} {noun(t.units)}</span> : null}
                  <button type="button" className="p-ed-x" aria-label={`Remove ${t.title}`} onClick={() => setDraft((d) => removeDraftNode(d, t.key))}><CloseIcon /></button>
                </li>
              ))}
              {topics.length > shownTopics.length && (
                <li><button type="button" className="p-ed-more" onClick={() => setShowAllTopics(true)}>+ {topics.length - shownTopics.length} more {sectioned ? 'topics' : 'items'}, after these</button></li>
              )}
              {!topics.length && <li className="p-ed-more static">Nothing open yet. Add one below or paste a list.</li>}
            </ul>
            <form className="p-ed-input" onSubmit={(e) => { e.preventDefault(); addTopic(); }}>
              <label htmlFor={ids.topic} className="sr-only">{sectioned ? 'New topic name' : 'New item name'}</label>
              <input id={ids.topic} type="text" value={topic} maxLength={240} onChange={(e) => setTopic(e.target.value)}
                placeholder={sessions ? 'Session, like Push' : sectioned ? 'Topic, like Floyd-Warshall' : 'Item, like Two Sum'} />
              <button type="submit" className="press">Add</button>
            </form>
          </section>

          {(shownOthers.length > 0 || section !== undefined) && (
            <ul className="p-panel p-ed-sections" aria-label="Upcoming sections">
              {shownOthers.map(sectionRow)}
              {others.length > shownOthers.length && (
                <li><button type="button" className="p-ed-more" onClick={() => setShowAllSections(true)}>+ {others.length - shownOthers.length} more: {others.slice(shownOthers.length).map((g) => g.head.title).join(', ')}</button></li>
              )}
              {section !== undefined && (
                <li>
                  <form className="p-ed-input" onSubmit={(e) => { e.preventDefault(); addSection(); }}>
                    <label htmlFor={ids.section} className="sr-only">New section name</label>
                    <input id={ids.section} type="text" autoFocus value={section} maxLength={240} onChange={(e) => setSection(e.target.value)} placeholder="Section, like Intervals" />
                    <button type="submit" className="press">Add</button>
                  </form>
                </li>
              )}
            </ul>
          )}

          <section className="p-panel p-pad p-import" aria-label="Import a list">
            <div className="label">Import</div>
            <h2 className="p-h2 small"><strong>Paste</strong> a list</h2>
            <p className="p-note">{sessions ? 'One session per line, in the order you rotate them.' : 'A NeetCode-style list works. Section names on their own line, problems under them.'}</p>
            <label htmlFor={ids.paste} className="sr-only">List to import</label>
            <textarea id={ids.paste} rows={6} value={paste} onChange={(e) => { setPaste(e.target.value); setImported(undefined); }}
              placeholder={sessions ? 'Push\nPull\nLegs' : 'Graphs\nNumber of Islands\nClone Graph'} />
            {result && (
              <div className="p-import-hint" role="status"><Mark size={16} /><p>{pasteSummary(result, { one: noun(1), many: noun(2) })}</p></div>
            )}
            <button type="button" className="btn btn-primary center press p-import-btn" disabled={!imported && !(result && (result.added || result.sections))} onClick={doImport}>
              {imported ? <><CheckIcon size={18} sw={2} />Imported. Check {imported}</> : result?.added ? `Import ${result.added} ${noun(result.added)}` : 'Import'}
            </button>
          </section>
        </div>
      </div>
    </main>
  );
}
