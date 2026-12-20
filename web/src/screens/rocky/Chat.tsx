// The Rocky tab: AgentChat on the phone, DesktopChat at ≥1024px, the chat
// list (ChatList), Rocky off (RockyOff) and the budget bars (BudgetWarn,
// BudgetOver). The logic lives in @erid/core (useRockyConversation).

import { useMemo, useState } from 'react';
import { Link, Navigate, useNavigate, useParams } from 'react-router';
import {
  bengaluru, chatCost, chatItems, chatListLine, chatSubtitle, groupChats, modeOf, newestChat, placeholderFor, quickReplies,
  rockyCaps, rupees, useHomeClock, usePlansToday, useRockyBudget, useRockyChats, useRockyConversation, useRockyStatus,
  type ChatGroup, type QuickReply, type RockyMode,
} from '@erid/core';
import { useWide } from '../../useWide';
import { Alert } from '../../ui/parts';
import { MainNav } from '../../ui/nav';
import { NewChat } from './icons';
import { BudgetBanner, ChatLog, Composer, QuickReplies, RockyFigure, RockyHeader } from './parts';
import { ChatOptionsSheet, ChatSettingsSheet } from './sheets';

/** The owner's clock and zone, for "Today · 8:02 pm" and the list groups. */
function useZone() {
  const today = usePlansToday();
  const now = useHomeClock();
  return { now, timezone: today.data?.timezone ?? bengaluru.timezone };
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
                <li key={row.id}>
                  {/* TODO(API): long-press opens ChatActions (rename, trash) once the server has them. */}
                  <Link to={`/rocky/${row.id}`} className="r-chat-row">
                    <span className="r-list-main">
                      <span className="r-list-title">{row.title}</span>
                      <span className="r-list-sub">{row.mode === 'goals' && <span className="r-mode-dot" aria-hidden="true" />}{row.meta}</span>
                    </span>
                    <span className="mono r-list-end">{row.when}</span>
                  </Link>
                </li>
              ))}
            </ul>
          </section>
        ))}
        {/* TODO(API): the Trash row (ChatTrash) once chats can be trashed and restored. */}
      </div>
      <MainNav current="rocky" />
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
  const convo = useRockyConversation(chatId, { onCreated: (n) => navigate(`/rocky/${n}`, { replace: true }) });
  const budget = useRockyBudget(on);
  const { now, timezone } = useZone();
  const [sheet, setSheet] = useState<'settings' | 'options' | null>(null);
  const [fill, setFill] = useState<{ text: string; n: number }>();

  const usdInr = budget.usage.data?.budget.usd_inr;
  const provider = status.data?.model?.provider;
  const items = useMemo(() => chatItems(convo.messages, convo.live, { now, timezone, usdInr, provider }),
    [convo.messages, convo.live, now, timezone, usdInr, provider]);

  if (status.data && !on) return <RockyOff />;
  if (convo.transcript.isError && chatId !== undefined) return <Navigate to="/rocky/chats" replace />;

  const mode: RockyMode = modeOf(convo.chat);
  const subtitle = chatSubtitle(convo.chat, status.data?.model);
  const pick = (r: QuickReply) => (r.send ? void convo.send(r.text) : setFill({ text: r.text, n: Date.now() }));
  const monthBudget = budget.usage.data?.budget;
  const options = sheet === 'options' && (
    <ChatOptionsSheet
      onClose={() => setSheet(null)}
      chatCost={convo.messages.length ? rupees(chatCost(convo.messages, usdInr)) : undefined}
      month={monthBudget ? { spent: rupees(monthBudget.spent_inr), of: monthBudget.monthly_inr ? rupees(monthBudget.monthly_inr) : undefined } : undefined}
      onNew={() => { setSheet(null); navigate('/rocky/new'); }}
      // TODO(API): context (needs the model's context window), summary, rename and trash.
    />
  );
  const settings = sheet === 'settings' && rockyCaps.setMode && (
    // TODO(API): no endpoint sets a chat's mode yet; rockyCaps.setMode keeps this closed.
    <ChatSettingsSheet mode={mode} onMode={() => {}} onClose={() => setSheet(null)} />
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

  if (wide) {
    return (
      <div className="r-desk">
        <ChatColumn current={convo.chatId} />
        <main className="r-desk-main">
          <header className="r-desk-head">
            <div className="r-desk-title">
              <div className="r-desk-name">{convo.chat?.title ?? 'New chat'}</div>
              {onSubtitle
                ? <button type="button" className="r-desk-sub press" aria-label="Mode and model" onClick={onSubtitle}>{subtitle}</button>
                : <span className="r-desk-sub">{subtitle}</span>}
            </div>
            {/* TODO(API): "context 62%" and the header bar need the model's context window; the debug drawer is stage 4. */}
            <button type="button" className="r-icon press" aria-label="Chat options" onClick={() => setSheet('options')}><MoreDots /></button>
          </header>
          {bar}
          <div className="r-desk-log" role="log" aria-live="polite" aria-label="Conversation">
            <div className="r-desk-col">
              {items.length === 0 && <RockyFigure width={170} />}
              <ChatLog items={items} />
              {problem}
            </div>
          </div>
          <div className="r-desk-bottom"><div className="r-desk-col">{composer}</div></div>
        </main>
        {options}
        {settings}
      </div>
    );
  }

  return (
    <main className="r-screen r-chat">
      <RockyHeader title="Rocky" subtitle={subtitle} onBack={() => navigate('/rocky/chats')} onSubtitle={onSubtitle} onOptions={() => setSheet('options')} />
      {bar}
      <div className="r-log" role="log" aria-live="polite" aria-label="Conversation">
        <div className="r-log-inner">
          <RockyFigure />
          <ChatLog items={items} />
          {problem}
        </div>
      </div>
      <div className="r-bottom">{composer}</div>
      {options}
      {settings}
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
      {/* TODO(API): the Trash link at the bottom (ChatTrash) once chats can be trashed. */}
    </aside>
  );
}
