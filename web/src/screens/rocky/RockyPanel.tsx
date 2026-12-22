// The Rocky panel on DesktopHome: the newest chat, with an "open full chat"
// icon (approved with DesktopChat). Hidden when Rocky is off.

import { useMemo, useState } from 'react';
import { useNavigate } from 'react-router';
import {
  bengaluru, chatItems, localClock, modeOf, newestChat, placeholderFor, quickReplies, useHomeClock, useRockyBudget, useRockyChats,
  useRockyConversation, useRockyStatus, type QuickReply,
} from '@erid/core';
import { Alert } from '../../ui/parts';
import { chatCost, rupees } from '@erid/core';
import { Expand, More } from './icons';
import { ChatOptionsSheet } from './sheets';
import { useChatCards } from './cards/ChatCards';
import { BudgetBanner, ChatLog, Composer, QuickReplies, RockyFigure } from './parts';

export function useRockyOn() {
  const status = useRockyStatus();
  return status.data?.enabled === true;
}

export function RockyPanel({ timezone = bengaluru.timezone }: { timezone?: string }) {
  const navigate = useNavigate();
  const status = useRockyStatus();
  const { list } = useRockyChats();
  const newest = newestChat(list.data);
  const [created, setCreated] = useState<number>();
  const convo = useRockyConversation(newest?.id ?? created, { onCreated: setCreated });
  const budget = useRockyBudget();
  const now = useHomeClock();
  const [fill, setFill] = useState<{ text: string; n: number }>();
  const [options, setOptions] = useState(false);
  const usdInr = budget.usage.data?.budget.usd_inr;
  const provider = status.data?.model?.provider;
  const items = useMemo(() => chatItems(convo.messages, convo.live, { now, timezone, usdInr, provider }),
    [convo.messages, convo.live, now, timezone, usdInr, provider]);
  const mode = modeOf(convo.chat);
  const renderCard = useChatCards(convo.chatId, { timezone, today: localClock(now, timezone).date });
  const pick = (r: QuickReply) => (r.send ? void convo.send(r.text) : setFill({ text: r.text, n: Date.now() }));
  const full = () => navigate(convo.chatId ? `/rocky/${convo.chatId}` : '/rocky/new');
  return (
    <section className="r-panel" aria-label="Chat with Rocky">
      <header className="r-panel-head">
        <div className="r-panel-title"><div className="r-panel-name">Rocky</div><div className="r-panel-sub">knows your week</div></div>
        <button type="button" className="r-icon muted press" aria-label="Open the full chat" onClick={full}><Expand /></button>
        <button type="button" className="r-icon muted press" aria-label="Chat options" onClick={() => setOptions(true)}><More /></button>
      </header>
      {budget.bar && <BudgetBanner bar={budget.bar} onOk={budget.dismiss} />}
      <div className="r-panel-log" role="log" aria-live="polite" aria-label="Conversation">
        <div className="r-panel-inner">
          <RockyFigure width={190} />
          <div className="r-bubbles"><ChatLog items={items.filter((i) => i.kind !== 'day')} bubbles renderCard={renderCard} /></div>
          {convo.problem && <Alert>{convo.problem === 'lost' ? 'Lost the connection. Rocky may still be replying.' : "Couldn't send that. Try again."}</Alert>}
        </div>
      </div>
      <div className="r-panel-bottom">
        <QuickReplies replies={quickReplies(mode)} onPick={pick} disabled={convo.busy} />
        <Composer placeholder={placeholderFor(mode, true)} busy={convo.busy} onSend={convo.send} onStop={() => void convo.stop()} fill={fill} inputId="desk-input" />
      </div>
      {options && (
        <ChatOptionsSheet
          onClose={() => setOptions(false)}
          chatCost={convo.messages.length ? rupees(chatCost(convo.messages, usdInr)) : undefined}
          month={budget.usage.data ? { spent: rupees(budget.usage.data.budget.spent_inr), of: budget.usage.data.budget.monthly_inr ? rupees(budget.usage.data.budget.monthly_inr) : undefined } : undefined}
          onNew={() => { setOptions(false); navigate('/rocky/new'); }}
        />
      )}
    </section>
  );
}
