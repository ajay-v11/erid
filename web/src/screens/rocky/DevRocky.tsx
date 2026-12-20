// Dev-only gallery (/dev/rocky?show=…): the proposal and receipt cards in
// every state, and the screens whose API is not there yet (trash, rename,
// mode, context), all from fixtures. Taps change local state only.

import { useState } from 'react';
import { useSearchParams } from 'react-router';
import type { ChatItem, RockyMode } from '@erid/core';
import { MainNav } from '../../ui/nav';
import { ProposalCard } from './cards/ProposalCard';
import { ReceiptCard } from './cards/ReceiptCard';
import { newCards, receiptCards, stateCards } from './cards/fixtures';
import type { ProposalCardView } from './cards/cardView';
import { ChatLog, ModeDivider, Notice, QuickReplies, RockyHeader, SummaryDivider } from './parts';
import { ChatActionsSheet, ChatOptionsSheet, ChatSettingsSheet, TrashList } from './sheets';
import { quickReplies } from '@erid/core';
import { Composer } from './parts';
import { ChevronLeft } from '../../ui/icons';

function Live({ card }: { card: ProposalCardView }) {
  const [c, set] = useState(card);
  const to = (state: ProposalCardView['state']) => () => set((x) => ({ ...x, state }));
  return (
    <ProposalCard card={c} actions={{
      onApply: to('applied'), onUndo: to('undone'), onTweak: to('tweaking'), onCancelTweak: to('pending'),
      onApplyTweak: to('checking'), onRecheck: to('pending'), onDismiss: to('dismissed'), onRetry: to('pending'), onShow: to('pending'),
      onPick: (row, option) => set((x) => ({
        ...x, blocks: x.blocks.map((b) => (b.type === 'rows' ? { ...b, rows: b.rows.map((r, i) => (i === row ? { ...r, picked: option } : r)) } : b)),
      })),
    }} />
  );
}

const chatFixture = (mode: RockyMode): ChatItem[] => mode === 'general' ? [
  { kind: 'day', key: 'd', label: 'Today · 1:40 pm' },
  { kind: 'user', key: 'u1', text: 'explain kafka vs rabbitmq like I have 2 minutes' },
  { kind: 'rocky', key: 'r1', text: 'Kafka keeps a long log that many readers replay at their own pace. RabbitMQ hands each message to one worker and forgets it. Logs and replays, Kafka. Jobs and queues, RabbitMQ.' },
] : [
  { kind: 'user', key: 'u1', text: 'how far behind am I on reading?' },
  { kind: 'rocky', key: 'r1', text: 'Two sessions behind for the week. One tonight and one on Saturday closes it.', meta: { cost: '₹0.14' } },
  { kind: 'user', key: 'u2', text: 'and graphs?' },
  { kind: 'rocky', key: 'r2', text: 'Five of ten done, right on pace.', meta: { cost: '₹0.31', model: 'Grok 4.20 fast', note: "Sarvam didn't answer, so this one used the fallback" } },
];

function Phone({ children, context, subtitle = 'Goals · DeepSeek V4.1 Flash', bottom }: {
  children: React.ReactNode; context?: number; subtitle?: string; bottom?: React.ReactNode;
}) {
  return (
    <main className="r-screen r-chat">
      <RockyHeader title="Rocky" subtitle={subtitle} onBack={() => {}} onSubtitle={() => {}} onOptions={() => {}} context={context} />
      <div className="r-log"><div className="r-log-inner">{children}</div></div>
      {bottom ?? <div className="r-bottom">
        <QuickReplies replies={quickReplies('goals')} onPick={() => {}} />
        <Composer placeholder="Tell me what you did" busy={false} onSend={() => true} onStop={() => {}} />
      </div>}
    </main>
  );
}

function Scroll({ children }: { children: React.ReactNode }) {
  return (
    <main className="r-screen r-gallery">
      <RockyHeader title="Rocky" subtitle="Goals · DeepSeek V4.1 Flash" onBack={() => {}} onSubtitle={() => {}} onOptions={() => {}} />
      <div className="r-gallery-body">{children}</div>
    </main>
  );
}

export function DevRocky() {
  const [params] = useSearchParams();
  const show = params.get('show') ?? 'proposals';
  const [mode, setMode] = useState<RockyMode>('goals');
  const [confirming, setConfirming] = useState<number | undefined>(2);
  switch (show) {
    case 'proposals':
      return <Scroll>{newCards.map((c, i) => <div key={c.id} className="r-gallery-item"><div className="label r-day">{['Week · several moves at once', 'New goal, with a roadmap', 'Phase · fixed once it starts', "Month targets · locks, can't undo", 'Week placement', 'Journal draft'][i]}</div><Live card={c} /></div>)}</Scroll>;
    case 'states':
      return <Scroll>{stateCards.map(({ label, card }) => <div key={card.id} className="r-gallery-item"><div className="label r-day">{label}</div><Live card={card} /></div>)}</Scroll>;
    case 'receipts':
      return (
        <Scroll>
          {receiptCards.map(({ label, before, card, after }) => (
            <div key={card.id} className="r-gallery-item">
              <div className="label r-day">{label}</div>
              {before && <div className="r-me">{before}</div>}
              <ReceiptCard card={card} actions={{ onUndo: () => {}, onOpenMemory: () => {} }} />
              {after && <ChatLog items={[{ kind: 'rocky', key: 'a', text: after }]} />}
            </div>
          ))}
        </Scroll>
      );
    case 'indicators':
      return (
        <Phone context={88}>
          <SummaryDivider onView={() => {}} />
          <ChatLog items={chatFixture('goals')} />
          <Notice>This chat is getting long. Older messages get summarised soon so Rocky stays sharp.</Notice>
        </Phone>
      );
    case 'modes':
      return (
        <Phone subtitle="General · DeepSeek V4.1 Flash" bottom={<div className="r-bottom">
          <QuickReplies replies={quickReplies('general')} onPick={() => {}} />
          <Composer placeholder="Ask me anything" busy={false} onSend={() => true} onStop={() => {}} />
        </div>}>
          <ChatLog items={chatFixture('general')} />
          <ModeDivider text="Now in Goals · 1:42 pm" />
        </Phone>
      );
    case 'settings':
      return <Phone><ChatLog items={chatFixture('goals').slice(0, 2)} /><ChatSettingsSheet mode={mode} onMode={setMode} onClose={() => {}} /></Phone>;
    case 'options':
      return (
        <Phone context={62}>
          <ChatLog items={chatFixture('goals').slice(0, 2)} />
          <ChatOptionsSheet onClose={() => {}} context={{ used: '7.4k', of: '12k', percent: 62, mark: 80 }} chatCost="₹2.84"
            month={{ spent: '₹186', of: '₹500' }} summary={{ label: 'none yet' }} onNew={() => {}} onRename={() => {}} onTrash={() => {}} />
        </Phone>
      );
    case 'actions':
      return (
        <main className="r-screen r-list-screen">
          <MainNav current="rocky" />
          <ChatActionsSheet name="Evening check-in" onSave={() => {}} onTrash={() => {}} onClose={() => {}} />
        </main>
      );
    case 'trash':
      return (
        <main className="r-screen r-trash-screen">
          <div className="r-trash-top">
            <button type="button" className="back" aria-label="Chats"><ChevronLeft /></button>
            <span className="topbar-title">Chats</span>
          </div>
          <h1 className="r-trash-title">Trash</h1>
          <p className="r-trash-sub">Chats stay here for 30 days, then go for good.</p>
          <TrashList
            items={[
              { id: 1, title: 'Gym split ideas', meta: 'General · deleted 3 Dec', left: '14 days left' },
              { id: 2, title: 'Old reading list', meta: 'General · deleted 28 Nov', left: '9 days left' },
            ]}
            confirming={confirming} onRestore={() => {}} onDelete={setConfirming} onConfirm={() => setConfirming(undefined)}
            onKeep={() => setConfirming(undefined)} onEmpty={() => {}} />
          <div className="r-toast" role="status"><span>Restored. It is back in Chats.</span><button type="button" className="rc-link accent">Open</button></div>
          <MainNav current="rocky" />
        </main>
      );
    default:
      return null;
  }
}
