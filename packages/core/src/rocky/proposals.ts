import type { QueryClient } from '@tanstack/react-query';
import type { Schemas } from '../api/client';
import type { RockyEvent } from './stream';

export type RockyProposal = Schemas['RockyProposal'];
export type RockyCard = Schemas['RockyCard'];
export type RockyReceipt = Schemas['RockyReceipt'];
export type RockyCardLine = Schemas['RockyCardLine'];
export type RockyProposalAction = 'apply' | 'tweak' | 'dismiss' | 'undo' | 'recheck';

export const rockyKeys = {
  status: ['rocky', 'status'] as const,
  usage: ['rocky', 'usage'] as const,
  chats: ['rocky', 'chats'] as const,
  trash: ['rocky', 'trash'] as const,
  chat: (id: number) => ['rocky', 'chats', id] as const,
  proposals: (id: number) => ['rocky', 'chats', id, 'proposals'] as const,
};

/**
 * Put a proposal into a chat's list (by id, oldest first). A new pending
 * card supersedes older pending ones of the same tool, as the server does.
 */
export function upsertProposal(list: readonly RockyProposal[] | undefined, p: RockyProposal): RockyProposal[] {
  const out = (list ?? []).filter((x) => x.id !== p.id).map((x) =>
    p.status === 'pending' && p.type === 'propose' && x.status === 'pending' && x.tool === p.tool && x.id < p.id
      ? { ...x, status: 'superseded' as const }
      : x);
  out.push(p);
  return out.sort((a, b) => a.id - b.id);
}

/** What the card offers in its state. Tweak re-checks before applying. */
export function proposalActions(p: RockyProposal): RockyProposalAction[] {
  switch (p.status) {
    case 'pending': return p.type === 'propose' ? ['apply', 'tweak', 'dismiss'] : ['apply'];
    case 'applied': return p.can_undo ? ['undo'] : [];
    case 'stale': case 'failed': return ['recheck', 'dismiss'];
    case 'undone': case 'dismissed': return ['recheck'];
    default: return [];
  }
}

/** A pending card that can't be undone once applied (a month lock, a started phase). */
export const cantUndo = (p: RockyProposal) => p.status === 'pending' && !p.can_undo;

/** The cards and receipts a message carries, in order. */
export function messageProposals(list: readonly RockyProposal[] | undefined, message: Schemas['RockyMessage']): RockyProposal[] {
  const byId = new Map((list ?? []).map((p) => [p.id, p]));
  return (message.receipts ?? []).flatMap((r) => (r.proposal_id && byId.get(r.proposal_id)) || []);
}

/**
 * Keep caches in step with a live turn: a receipt event carries the new
 * card; a log changed Planning or the Journal, so their views refetch when
 * the turn is done. Returns whether the event changed data.
 */
export function cacheRockyEvent(qc: QueryClient, chatId: number, event: RockyEvent): boolean {
  const p = event.proposal;
  if (p) {
    qc.setQueryData<RockyProposal[]>(rockyKeys.proposals(chatId), (list) => upsertProposal(list, p));
    return p.type === 'log';
  }
  return false;
}

/** Planning and Journal views refetch after a card changes their data. */
export function refreshModules(qc: QueryClient) {
  return Promise.all([
    qc.invalidateQueries({ queryKey: ['plans'] }),
    qc.invalidateQueries({ queryKey: ['journal'] }),
  ]);
}
