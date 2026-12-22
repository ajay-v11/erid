// The cards in a real chat: views and actions come from useRockyCards.

import { useCallback } from 'react';
import { useRockyCards } from '@erid/core';
import { ProposalCard } from './ProposalCard';
import { ReceiptCard } from './ReceiptCard';

export function useChatCards(chatId: number | undefined, zone: { timezone: string; today: string }) {
  const cards = useRockyCards(chatId, zone);
  const { card } = cards;
  return useCallback((id: number) => {
    const c = card(id);
    if (!c) return null;
    return c.kind === 'proposal'
      ? <ProposalCard card={c.view} actions={c.actions} />
      : <ReceiptCard card={c.view} actions={c.actions} />;
  }, [card]);
}
