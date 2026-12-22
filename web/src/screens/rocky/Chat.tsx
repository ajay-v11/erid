// The Rocky tab: AgentChat on the phone, DesktopChat at ≥1024px, the chat
// list (ChatList), Rocky off (RockyOff) and the budget bars (BudgetWarn,
// BudgetOver). The logic lives in @erid/core (useRockyConversation).

import { useMemo, useRef, useState } from 'react';
import { Link, Navigate, useNavigate, useParams } from 'react-router';
import {
  bengaluru, chatCost, chatItems, chatListLine, chatSubtitle, contextUse, dayLabel, groupChats, localClock, modeName, modeOf,
  newestChat, offersGoals, placeholderFor, quickReplies, rockyCaps, rupees, trashCount, trashItems, useHomeClock, usePlansToday,
  useRockyBudget, useRockyChatActions, useRockyChatMode, useRockyChats, useRockyConversation, useRockyStatus, useRockyTrash,
  type ChatGroup, type ChatRow, type QuickReply, type RockyMode,
} from '@erid/core';
import { useWide } from '../../useWide';
import { Alert } from '../../ui/parts';
import { MainNav } from '../../ui/nav';
import { ChevronLeft } from '../../ui/icons';
import { ChevronDown, ChevronRight, NewChat, Trash } from './icons';
import { useChatCards } from './cards/ChatCards';
import { BudgetBanner, ChatLog, Composer, QuickReplies, RockyFigure, RockyHeader } from './parts';
import { ChatActionsSheet, ChatOptionsSheet, ChatSettingsSheet, TrashList } from './sheets';

/** The owner's clock and zone, for "Today · 8:02 pm" and the list groups. */
function useZone() {
  const today = usePlansToday();
  const now = useHomeClock();
  const timezone = today.data?.timezone ?? bengaluru.timezone;
  return { now, timezone, today: localClock(now, timezone).date };
}

/** Long-press (or right-click) on a row opens ChatActions. */
function useLongPress(onLong: () => void) {
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  const fired = useRef(false);
  const clear = () => clearTimeout(timer.current);
  return {
    onPointerDown: () => { fired.current = false; clear(); timer.current = setTimeout(() => { fired.current = true; onLong(); }, 500); },
    onPointerUp: clear, onPointerLeave: clear, onPointerCancel: clear,
    onContextMenu: (e: { preventDefault: () => void }) => { e.preventDefault(); clear(); fired.current = true; onLong(); },
    onClickCapture: (e: { preventDefault: () => void; stopPropagation: () => void }) => {
      if (fired.current) { e.preventDefault(); e.stopPropagation(); fired.current = false; }
    },
  };
}

function ChatRowLink({ row, onLong }: { row: ChatRow; onLong: (row: ChatRow) => void }) {
  const press = useLongPress(() => onLong(row));
  return (
    <Link to={`/rocky/${row.id}`} className="r-chat-row" {...press}>
      <span className="r-list-main">
        <span className="r-list-title">{row.title}</span>
        <span className="r-list-sub">{row.mode === 'goals' && <span className="r-mode-dot" aria-hidden="true" />}{row.meta}</span>
      </span>
      <span className="mono r-list-end">{row.when}</span>
    </Link>
  );
}

/** /rocky: open the newest chat (a new one when there is none). */
export function RockyTab() {
  const status = useRockyStatus();
  const on = status.data?.enabled === true;
  const { list } = useRockyChats(on);
  if (status.data && !on) return <RockyOff />;
  if (status.isError || list.isError) return <RockyWaiting failed />;
  if (!list.data) return <RockyWaiting />;
  const newest = newestChat(list.data);
  return <Navigate to={newest ? `/rocky/${newest.id}` : '/rocky/new'} replace />;
}

function RockyWaiting({ failed = false }: { failed?: boolean }) {
  return (
    <main className="r-screen r-waiting">
      {failed ? <Alert>Couldn't reach Rocky. Check the connection and try again.</Alert> : <span className="pulse">Opening Rocky…</span>}
    </main>
  );
}

export function RockyOff() {
  const wide = useWide();
  const body = (
    <div className="r-off">
      <RockyFigure width={150} off />
      <h1 className="r-off-title"><strong>Rocky</strong> is off</h1>
      <p className="r-off-sub">No model is set up yet. Add a key on the web, in Settings › Models, and Rocky wakes up.</p>
      <section className="rc-card r-off-card" aria-label="Meanwhile">
        <span className="label">Meanwhile</span>
        <p>Plans, rituals and your journal all work without Rocky. Notes from Rocky are simply hidden until then.</p>
      </section>
    </div>
  );
  if (wide) return <main className="r-desk-off">{body}</main>;
  return (
    <main className="r-screen r-off-screen">
      <header className="r-plain-head"><span>Rocky</span></header>
      {body}
      <MainNav current="rocky" />
    </main>
  );
}

/** ChatList: Rocky tab › Chats. */
export function ChatListScreen() {
  const wide = useWide();
  const navigate = useNavigate();
  const status = useRockyStatus();
  const on = status.data?.enabled === true;
  const { list } = useRockyChats(on);
  const trash = useRockyTrash(on);
  const actions = useRockyChatActions();
  const [acting, setActing] = useState<ChatRow>();
  const { now, timezone } = useZone();
  if (wide) return <Navigate to="/rocky" replace />;
  if (status.data && !on) return <RockyOff />;
  const groups = list.data ? groupChats(list.data, now, timezone) : [];
  return (
    <main className="r-screen r-list-screen">
      <div className="r-list-sky" aria-hidden="true"><div className="r-list-plate" /><div className="r-far" /><div className="r-list-shade" /></div>
      <header className="r-list-head">
        <span className="r-list-brand">Rocky</span>
        <button type="button" className="r-new press" onClick={() => navigate('/rocky/new')}><NewChat size={18} /><span>New chat</span></button>
      </header>
      <div className="r-list-hero">
        <h1><strong>Your</strong> chats</h1>
        <p>{list.data ? chatListLine(list.data.length) : list.isError ? "Couldn't load your chats." : ' '}</p>
      </div>
      <div className="r-list-body">
        {groups.map((g) => (
          <section key={g.label} aria-label={g.label}>
            <div className="label r-group">{g.label}</div>
            <ul className="r-chats">
              {g.rows.map((row) => (
                <li key={row.id}><ChatRowLink row={row} onLong={setActing} /></li>
              ))}
            </ul>
          </section>
        ))}
        <button type="button" className="r-trash-row press" onClick={() => navigate('/rocky/trash')}>
          <span className="r-trash-row-icon"><Trash size={20} /></span>
          <span className="r-trash-row-label">Trash</span>
          {!!trash.list.data?.length && <span className="mono r-trash-row-n">{trash.list.data.length}</span>}
          <span className="r-trash-row-icon"><ChevronRight /></span>
        </button>
      </div>
      <MainNav current="rocky" />
      {acting && (
        <ChatActionsSheet name={acting.title} onClose={() => setActing(undefined)}
          onSave={(title) => actions.rename.mutate({ id: acting.id, title }, { onSuccess: () => setActing(undefined) })}
          onTrash={() => actions.trash.mutate(acting.id, { onSuccess: () => setActing(undefined) })} />
      )}
    </main>
  );
}

/** /rocky/:id (or /rocky/new): one chat. */
export function ChatScreen() {
  const { id } = useParams();
  const chatId = id && id !== 'new' && /^\d+$/.test(id) ? Number(id) : undefined;
  const wide = useWide();
  const navigate = useNavigate();
  const status = useRockyStatus();
  const on = status.data?.enabled === true;
  const [newMode, setNewMode] = useState<RockyMode>('goals');
  const convo = useRockyConversation(chatId, {
    mode: newMode,
    onCreated: (n) => navigate(`/rocky/${n}`, { replace: true }) });
  const budget = useRockyBudget(on);
  const { now, timezone, today } = useZone();
  const [sheet, setSheet] = useState<'settings' | 'options' | 'actions' | null>(null);
  const [fill, setFill] = useState<{ text: string; n: number }>();
  const [marks, setMarks] = useState<{ chat: number; after: number; text: string }[]>([]);
  const renderCard = useChatCards(convo.chatId, { timezone, today });
  const setMode = useRockyChatMode(convo.chatId ?? 0);
  const chatActions = useRockyChatActions();

  const usdInr = budget.usage.data?.budget.usd_inr;
  const provider = status.data?.model?.provider;
  const chatMarks = useMemo(() => marks.filter((m) => m.chat === convo.chatId), [marks, convo.chatId]);
  const items = useMemo(() => chatItems(convo.messages, convo.live, { now, timezone, usdInr, provider, marks: chatMarks }),
    [convo.messages, convo.live, now, timezone, usdInr, provider, chatMarks]);

  if (status.data && !on) return <RockyOff />;
  if (convo.transcript.isError && chatId !== undefined) return <Navigate to="/rocky/chats" replace />;

  const mode: RockyMode = convo.chat ? modeOf(convo.chat) : newMode;
  const context = rockyCaps.contextWindow ? contextUse(convo.messages, status.data?.context_limit) : undefined;
  const switchMode = (next: RockyMode) => {
    if (convo.chatId === undefined) return setNewMode(next); // made with this mode on the first send
    if (next === mode) return;
    const after = convo.messages.reduce((n, m) => Math.max(n, m.id), 0);
    setMode.mutate(next, {
      onSuccess: () => {
        if (after) setMarks((l) => [...l.filter((m) => !(m.chat === convo.chatId && m.after === after)),
          { chat: convo.chatId!, after, text: `Now in ${modeName(next)} · ${dayLabel(new Date().toISOString(), new Date(), timezone).split(' · ')[1]}` }]);
      },
    });
  };
  const lastReply = [...convo.messages].reverse().find((m) => m.role === 'assistant');
  const under = rockyCaps.setMode && lastReply && offersGoals(mode, convo.messages, convo.busy)
    ? { [`m${lastReply.id}`]: <button type="button" className="r-switch press" onClick={() => switchMode('goals')}>Switch to Goals</button> }
    : undefined;
  const subtitle = chatSubtitle(convo.chat, status.data?.model);
  const pick = (r: QuickReply) => (r.send ? void convo.send(r.text) : setFill({ text: r.text, n: Date.now() }));
  const monthBudget = budget.usage.data?.budget;
  const options = sheet === 'options' && (
    <ChatOptionsSheet
      onClose={() => setSheet(null)}
      chatCost={convo.messages.length ? rupees(chatCost(convo.messages, usdInr)) : undefined}
      month={monthBudget ? { spent: rupees(monthBudget.spent_inr), of: monthBudget.monthly_inr ? rupees(monthBudget.monthly_inr) : undefined } : undefined}
      context={context}
      onNew={() => { setSheet(null); navigate('/rocky/new'); }}
      onRename={rockyCaps.rename && convo.chatId !== undefined ? () => setSheet('actions') : undefined}
      onTrash={rockyCaps.trash && convo.chatId !== undefined ? () => trashChat() : undefined}
      // TODO(stage 4): the summary of earlier messages.
    />
  );
  function trashChat() {
    if (convo.chatId === undefined) return;
    chatActions.trash.mutate(convo.chatId, { onSuccess: () => { setSheet(null); navigate('/rocky/chats', { replace: true }); } });
  }
  const actionsSheet = sheet === 'actions' && convo.chat && (
    <ChatActionsSheet name={convo.chat.title} onClose={() => setSheet(null)} onTrash={trashChat}
      onSave={(title) => chatActions.rename.mutate({ id: convo.chat!.id, title }, { onSuccess: () => setSheet(null) })} />
  );
  const settings = sheet === 'settings' && rockyCaps.setMode && (
    <ChatSettingsSheet mode={mode} onMode={switchMode} onClose={() => setSheet(null)} />
  );
  const problem = convo.problem && (
    <Alert>
      {convo.problem === 'send' ? "Couldn't send that. Check the connection and try again."
        : convo.problem === 'stop' ? "Couldn't stop the reply. Try again."
        : 'Lost the connection. Rocky may still be replying; open the chat again in a moment.'}
    </Alert>
  );
  const composer = (
    <>
      <QuickReplies replies={quickReplies(mode)} onPick={pick} disabled={convo.busy} />
      <Composer placeholder={placeholderFor(mode, wide)} busy={convo.busy} onSend={convo.send} onStop={() => void convo.stop()} fill={fill} />
    </>
  );
  const bar = budget.bar && <BudgetBanner bar={budget.bar} onOk={budget.dismiss} />;
  const onSubtitle = rockyCaps.setMode ? () => setSheet('settings') : undefined;
  const log = <ChatLog items={items} renderCard={renderCard} under={under} />;

  if (wide) {
    return (
      <div className="r-desk">
        <ChatColumn current={convo.chatId} />
        <main className="r-desk-main">
          <header className="r-desk-head">
            {context && <span className={`r-head-bar${context.percent >= 80 ? ' gold' : ''}`} style={{ width: `${context.percent}%` }} aria-hidden="true" />}
            <div className="r-desk-title">
              <div className="r-desk-name">{convo.chat?.title ?? 'New chat'}</div>
              {onSubtitle
                ? <button type="button" className="r-desk-sub press" aria-label="Mode and model" onClick={onSubtitle}>{subtitle}<ChevronDown /></button>
                : <span className="r-desk-sub">{subtitle}</span>}
            </div>
            {context && <span className="mono r-desk-context" title="Context used">context {context.percent}%</span>}
            {/* TODO(stage 4): the debug drawer. */}
            <button type="button" className="r-icon press" aria-label="Chat options" onClick={() => setSheet('options')}><MoreDots /></button>
          </header>
          {bar}
          <div className="r-desk-log" role="log" aria-live="polite" aria-label="Conversation">
            <div className="r-desk-col">
              {items.length === 0 && <RockyFigure width={170} />}
              {log}
              {problem}
            </div>
          </div>
          <div className="r-desk-bottom"><div className="r-desk-col">{composer}</div></div>
        </main>
        {options}
        {settings}
        {actionsSheet}
      </div>
    );
  }

  return (
    <main className="r-screen r-chat">
      <RockyHeader title="Rocky" subtitle={subtitle} onBack={() => navigate('/rocky/chats')} onSubtitle={onSubtitle} onOptions={() => setSheet('options')} context={context?.percent} />
      {bar}
      <div className="r-log" role="log" aria-live="polite" aria-label="Conversation">
        <div className="r-log-inner">
          <RockyFigure />
          {log}
          {problem}
        </div>
      </div>
      <div className="r-bottom">{composer}</div>
      {options}
      {settings}
      {actionsSheet}
    </main>
  );
}

const MoreDots = () => (
  <svg width="24" height="24" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><circle cx="5.5" cy="12" r="1.5" /><circle cx="12" cy="12" r="1.5" /><circle cx="18.5" cy="12" r="1.5" /></svg>
);

/** DesktopChat's Chats column. */
function ChatColumn({ current }: { current?: number }) {
  const navigate = useNavigate();
  const { list } = useRockyChats();
  const trash = useRockyTrash();
  const { now, timezone } = useZone();
  const groups: ChatGroup[] = list.data ? groupChats(list.data, now, timezone) : [];
  return (
    <aside className="r-col" aria-label="Chats">
      <div className="r-col-head">
        <span className="r-col-title">Chats</span>
        <button type="button" className="r-col-new press" onClick={() => navigate('/rocky/new')}><NewChat size={18} />New chat</button>
      </div>
      <div className="r-col-scroll">
        {groups.map((g) => (
          <section key={g.label} aria-label={g.label}>
            <div className="label r-col-group">{g.label}</div>
            {g.rows.map((row) => (
              <Link key={row.id} to={`/rocky/${row.id}`} className="r-col-row" aria-current={row.id === current ? 'page' : undefined}>
                <span className="r-list-main">
                  <span className="r-col-row-title">{row.title}</span>
                  <span className="r-col-row-sub">{row.mode === 'goals' && <span className="r-mode-dot" aria-hidden="true" />}{row.meta}</span>
                </span>
                <span className="mono r-col-when">{row.when}</span>
              </Link>
            ))}
          </section>
        ))}
      </div>
      <Link to="/rocky/trash" className="r-col-trash press"><Trash size={18} /><span>Trash</span>{!!trash.list.data?.length && <span className="mono">{trash.list.data.length}</span>}</Link>
    </aside>
  );
}

/** ChatTrash: Restore, Delete forever (asks once), Empty trash. */
export function TrashScreen() {
  const navigate = useNavigate();
  const wide = useWide();
  const status = useRockyStatus();
  const on = status.data?.enabled === true;
  const trash = useRockyTrash(on);
  const { now, timezone } = useZone();
  const [confirming, setConfirming] = useState<number>();
  const [restored, setRestored] = useState<number>();
  if (status.data && !on) return <RockyOff />;
  const items = trash.list.data ? trashItems(trash.list.data, now, timezone) : [];
  const body = (
    <>
      <h1 className="r-trash-title">Trash</h1>
      <p className="r-trash-sub">Chats stay here for 30 days, then go for good.</p>
      {trash.list.isError && <Alert>Couldn't load the trash.</Alert>}
      {trash.list.data && (items.length
        ? <TrashList items={items} confirming={confirming}
            onRestore={(id) => trash.restore.mutate(id, { onSuccess: () => setRestored(id) })}
            onDelete={setConfirming} onKeep={() => setConfirming(undefined)}
            onConfirm={(id) => trash.remove.mutate(id, { onSuccess: () => setConfirming(undefined) })}
            onEmpty={() => trash.empty.mutate()} />
        : <div className="label r-trash-count">{trashCount(0)}</div>)}
      {restored !== undefined && (
        <div className="r-toast" role="status">
          <span>Restored. It is back in Chats.</span>
          <button type="button" className="rc-link accent press" onClick={() => navigate(`/rocky/${restored}`)}>Open</button>
        </div>
      )}
    </>
  );
  if (wide) {
    return (
      <div className="r-desk">
        <ChatColumn />
        <main className="r-desk-main r-desk-trash"><div className="r-desk-col">{body}</div></main>
      </div>
    );
  }
  return (
    <main className="r-screen r-trash-screen">
      <div className="r-trash-top">
        <button type="button" className="back press" aria-label="Chats" onClick={() => navigate('/rocky/chats')}><ChevronLeft /></button>
        <span className="topbar-title">Chats</span>
      </div>
      {body}
      <MainNav current="rocky" />
    </main>
  );
}
