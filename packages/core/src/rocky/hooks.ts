import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { isApiError, type Schemas } from '../api/client';
import { useCore } from '../context';
import { cacheRockyEvent, refreshModules, rockyKeys, upsertProposal, type RockyProposal } from './proposals';
import { followRocky, IncompleteStream } from './stream';
import { usePlansGoals } from '../plans/hooks';
import {
  pickDay, proposalCardView, receiptCardView, tweakable, tweakedOps,
  type CardOptions, type CardUi, type ProposalActions, type ProposalCardView, type ReceiptActions, type ReceiptCardView,
} from './cards';
import { applyRockyEvent, budgetBar, budgetDismissKey, startTurn, type LiveTurn } from './chat';

const chats = rockyKeys.chats;
const persona = ['rocky', 'persona'] as const;

export function useRockyStatus() {
  const { api: { rocky } } = useCore();
  return useQuery({ queryKey: rockyKeys.status, queryFn: rocky.status });
}

export function useRockyModels() {
  const { api: { rocky } } = useCore();
  return useQuery({ queryKey: ['rocky', 'models'], queryFn: rocky.models });
}

export function useRockyPersona() {
  const { api: { rocky } } = useCore();
  const qc = useQueryClient();
  const current = useQuery({ queryKey: persona, queryFn: rocky.persona });
  const save = useMutation({
    mutationFn: rocky.savePersona,
    onSuccess: (saved) => { qc.setQueryData(persona, saved); },
  });
  return { current, save };
}

export function useRockyChats(enabled = true) {
  const { api: { rocky } } = useCore();
  const qc = useQueryClient();
  const list = useQuery({ queryKey: chats, queryFn: rocky.chats, enabled });
  const create = useMutation({
    mutationFn: rocky.create,
    onSuccess: () => qc.invalidateQueries({ queryKey: chats, exact: true }),
  });
  return { list, create };
}

/** Switch a chat between Goals and General; the next message uses it. */
export function useRockyChatMode(id: number) {
  const { api: { rocky } } = useCore();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (mode: Schemas['RockyMode']) => rocky.setMode(id, mode),
    onSuccess: (chat) => {
      qc.setQueryData<Schemas['RockyTranscript']>(rockyKeys.chat(id), (t) => t && { ...t, chat });
      void qc.invalidateQueries({ queryKey: rockyKeys.chats, exact: true });
    },
  });
}

/**
 * A chat's proposal cards and log receipts, with their actions. Messages
 * name theirs in receipts[].proposal_id (see messageProposals). A stale
 * apply or undo rejects with ApiError `stale`; the card in the cache is
 * already updated from it. Apply and undo refresh Planning and Journal.
 */
export function useRockyProposals(chatId: number | undefined) {
  const { api: { rocky } } = useCore();
  const qc = useQueryClient();
  const key = rockyKeys.proposals(chatId ?? 0);
  const list = useQuery({ queryKey: key, queryFn: () => rocky.proposals(chatId!), enabled: chatId !== undefined });
  const put = (p: RockyProposal) => qc.setQueryData<RockyProposal[]>(key, (l) => upsertProposal(l, p));
  const onError = (err: unknown) => {
    if (isApiError(err, 'stale') && err.proposal) put(err.proposal);
  };
  const apply = useMutation({
    mutationFn: ({ id, ops }: { id: number; ops?: Schemas['RockyApplyInput']['ops'] }) => rocky.apply(id, ops),
    onSuccess: put,
    onError,
    onSettled: () => refreshModules(qc),
  });
  const undo = useMutation({
    mutationFn: (id: number) => rocky.undo(id),
    onSuccess: put,
    onError,
    onSettled: () => refreshModules(qc),
  });
  const recheck = useMutation({ mutationFn: (id: number) => rocky.recheck(id), onSuccess: put });
  const dismiss = useMutation({ mutationFn: (id: number) => rocky.dismiss(id), onSuccess: put });
  // Tweak: check edited ops before applying them (the pebbles' "Checking…").
  const preview = useMutation({
    mutationFn: ({ id, ops }: { id: number; ops: Schemas['RockyPreviewInput']['ops'] }) => rocky.preview(id, ops),
  });
  return { list, apply, undo, recheck, dismiss, preview };
}

/** This month's model spend and budget. Off (404) when the models module is. */
export function useRockyUsage(enabled = true) {
  const { api: { models } } = useCore();
  return useQuery({ queryKey: rockyKeys.usage, queryFn: models.usage, enabled, staleTime: 60_000 });
}

/** The budget bar for the chat header, and OK for the 80% heads-up (once a month). */
export function useRockyBudget(enabled = true) {
  const { platform: { storage } } = useCore();
  const usage = useRockyUsage(enabled);
  const [dismissed, setDismissed] = useState(() => storage.get(budgetDismissKey));
  const bar = budgetBar(usage.data?.budget, usage.data?.month, dismissed);
  const dismiss = useCallback(() => {
    if (bar?.kind !== 'warn') return;
    storage.set(budgetDismissKey, bar.key);
    setDismissed(bar.key);
  }, [bar, storage]);
  return { usage, bar, dismiss };
}

export type ConversationProblem = 'send' | 'lost' | 'stop' | undefined;

/**
 * One chat as the screen uses it: the transcript, the live turn while Rocky
 * replies, send (creating the chat first when there is none yet), stop, and
 * picking up a reply still running when the screen opens. A cut stream
 * resumes by sequence; a busy chat (409) is followed instead of re-sent.
 */
export function useRockyConversation(id: number | undefined, opts: { onCreated?: (id: number) => void; /** The mode a new chat starts in. */ mode?: Schemas['RockyMode'] } = {}) {
  const { api: { rocky } } = useCore();
  const qc = useQueryClient();
  const [chatId, setChatId] = useState(id);
  const [live, setLive] = useState<LiveTurn | null>(null);
  const [problem, setProblem] = useState<ConversationProblem>();
  const running = useRef<AbortController | null>(null);
  const onCreated = useRef(opts.onCreated);
  onCreated.current = opts.onCreated;

  // Another chat was opened: drop this one's stream.
  if (id !== undefined && id !== chatId) {
    running.current?.abort();
    running.current = null;
    setChatId(id);
    setLive(null);
    setProblem(undefined);
  }

  const transcript = useQuery({
    queryKey: rockyKeys.chat(chatId ?? 0),
    queryFn: () => rocky.chat(chatId!),
    enabled: chatId !== undefined,
  });

  useEffect(() => () => running.current?.abort(), []);

  const offCheck = useCallback((err: unknown) => {
    if (isApiError(err, 'rocky_off')) void qc.invalidateQueries({ queryKey: rockyKeys.status });
  }, [qc]);

  const follow = useCallback(async (cid: number, input: { text: string } | { after: number }, turn: LiveTurn): Promise<boolean> => {
    running.current?.abort();
    const ac = new AbortController();
    running.current = ac;
    setLive(turn);
    setProblem(undefined);
    let ok = true;
    let changed = false;
    try {
      await followRocky({
        open: () => ('text' in input ? rocky.send(cid, input.text, ac.signal) : rocky.live(cid, input.after, ac.signal)),
        follow: !('text' in input),
        after: 'text' in input ? undefined : input.after,
        resume: (after, epoch) => rocky.live(cid, after, ac.signal, epoch),
        reload: async () => {
          const fresh = await rocky.chat(cid);
          qc.setQueryData(rockyKeys.chat(cid), fresh);
          return fresh;
        },
        onEvent: (e) => {
          // Cards go into the proposals cache; a log changed Planning or the Journal.
          if (cacheRockyEvent(qc, cid, e)) changed = true;
          setLive((t) => (t ? applyRockyEvent(t, e) : t));
        },
        signal: ac.signal,
      });
    } catch (err) {
      if (ac.signal.aborted) return false;
      if ('text' in input && isApiError(err, 'conflict')) {
        // A reply is already running here (another tab): follow it.
        running.current = null;
        return follow(cid, { after: 0 }, { ...turn, sent: undefined });
      }
      offCheck(err);
      ok = false;
      // Cut and never came back: Rocky may still be replying on the server.
      setProblem(err instanceof IncompleteStream ? 'lost' : 'send');
    }
    if (changed) void refreshModules(qc);
    if (ac.signal.aborted) return ok;
    running.current = null;
    await qc.refetchQueries({ queryKey: rockyKeys.chat(cid), exact: true }).catch(() => {});
    setLive(null);
    void qc.invalidateQueries({ queryKey: chats, exact: true });
    void qc.invalidateQueries({ queryKey: rockyKeys.proposals(cid), exact: true });
    void qc.invalidateQueries({ queryKey: rockyKeys.usage });
    return ok;
  }, [offCheck, qc, rocky]);

  // Opened while a reply is still running: follow it from the start of the turn.
  const data = transcript.data;
  useEffect(() => {
    if (chatId === undefined || !data?.running || running.current) return;
    void follow(chatId, { after: 0 }, startTurn(data.messages));
  }, [chatId, data, follow]);

  const send = useCallback(async (text: string): Promise<boolean> => {
    const clean = text.trim();
    if (!clean || running.current) return false;
    let cid = chatId;
    let messages = transcript.data?.messages ?? [];
    if (cid === undefined) {
      try {
        const chat = await rocky.create(opts.mode);
        cid = chat.id;
        messages = [];
        qc.setQueryData(rockyKeys.chat(cid), { chat, messages, running: false });
        setChatId(cid);
        void qc.invalidateQueries({ queryKey: chats, exact: true });
        onCreated.current?.(cid);
      } catch (err) {
        offCheck(err);
        setProblem('send');
        return false;
      }
    }
    return follow(cid, { text: clean }, startTurn(messages, clean));
  }, [chatId, follow, offCheck, opts.mode, qc, rocky, transcript.data]);

  const stop = useCallback(async () => {
    if (chatId === undefined) return;
    try {
      await rocky.stop(chatId);
    } catch (err) {
      offCheck(err);
      setProblem('stop');
    }
  }, [chatId, offCheck, rocky]);

  return {
    chatId,
    transcript,
    chat: transcript.data?.chat,
    messages: transcript.data?.messages ?? [],
    live,
    busy: live !== null,
    problem,
    send,
    stop,
  };
}

/** Rename and trash a chat; the list and the transcript follow. */
export function useRockyChatActions() {
  const { api: { rocky } } = useCore();
  const qc = useQueryClient();
  const refresh = () => Promise.all([
    qc.invalidateQueries({ queryKey: rockyKeys.chats, exact: true }),
    qc.invalidateQueries({ queryKey: rockyKeys.trash }),
  ]);
  const rename = useMutation({
    mutationFn: ({ id, title }: { id: number; title: string }) => rocky.rename(id, title),
    onSuccess: (chat) => {
      qc.setQueryData<Schemas['RockyTranscript']>(rockyKeys.chat(chat.id), (t) => t && { ...t, chat });
      void refresh();
    },
  });
  const trash = useMutation({
    mutationFn: (id: number) => rocky.trash(id),
    onSuccess: (_, id) => {
      qc.setQueryData<Schemas['RockyChat'][]>(rockyKeys.chats, (l) => l?.filter((c) => c.id !== id));
      void refresh();
    },
  });
  return { rename, trash };
}

/** The trash: restore, delete one for good, or empty it. */
export function useRockyTrash(enabled = true) {
  const { api: { rocky } } = useCore();
  const qc = useQueryClient();
  const list = useQuery({ queryKey: rockyKeys.trash, queryFn: rocky.trashed, enabled });
  const drop = (id?: number) => qc.setQueryData<Schemas['RockyChat'][]>(rockyKeys.trash, (l) => (id === undefined ? [] : l?.filter((c) => c.id !== id)));
  const restore = useMutation({
    mutationFn: (id: number) => rocky.restore(id),
    onSuccess: (_, id) => {
      drop(id);
      void qc.invalidateQueries({ queryKey: rockyKeys.chats, exact: true });
    },
  });
  const remove = useMutation({ mutationFn: (id: number) => rocky.deleteForever(id), onSuccess: (_, id) => drop(id) });
  const empty = useMutation({ mutationFn: () => rocky.emptyTrash(), onSuccess: () => drop() });
  return { list, restore, remove, empty };
}

export type RockyCardItem =
  | { kind: 'proposal'; view: ProposalCardView; actions: ProposalActions }
  | { kind: 'receipt'; view: ReceiptCardView; actions: ReceiptActions };

/** The ops a failed Apply sent, so Try again sends the same tweak. */
type CardState = CardUi & { ops?: RockyProposal['ops'] };

/**
 * A chat's cards ready to render: the view for each proposal id and its
 * actions. Tweak previews the edited ops, then applies them; Check again,
 * Try again, Apply again and Show recheck (Try and Apply again then apply).
 * When the owner says no in chat, Rocky closes the card (close_proposal) and
 * the list refetches after the turn.
 */
export function useRockyCards(chatId: number | undefined, opts: Omit<CardOptions, 'goalColour'>) {
  const { list, apply, undo, recheck, dismiss, preview } = useRockyProposals(chatId);
  const goals = usePlansGoals();
  const [ui, setUi] = useState<Record<number, CardState>>({});
  const set = useCallback((id: number, next: CardState | undefined) => setUi((u) => {
    const out = { ...u };
    if (next) out[id] = next; else delete out[id];
    return out;
  }), []);
  const colours = useMemo(() => new Map((goals.data ?? []).map((g) => [g.id, g.colour])), [goals.data]);
  const options: CardOptions = { ...opts, goalColour: (id) => colours.get(id) };
  const byId = useMemo(() => new Map((list.data ?? []).map((p) => [p.id, p])), [list.data]);

  const ignore = () => {};
  const doApply = (id: number, ops?: RockyProposal['ops']) => {
    set(id, { mode: 'applying' });
    apply.mutateAsync({ id, ops }).then(() => set(id, undefined), (err: unknown) => {
      if (isApiError(err, 'stale')) return set(id, undefined);
      // The answer may be all that was lost: read the card again before offering Try again.
      void list.refetch();
      set(id, { mode: 'failed', problem: isApiError(err) ? err.message : "The server didn't answer", ops });
    });
  };
  const again = (id: number, thenApply: boolean) => {
    recheck.mutateAsync(id).then((p) => { if (thenApply && p.status === 'pending') doApply(id); }).catch(ignore);
  };

  const card = (id: number): RockyCardItem | undefined => {
    const p = byId.get(id);
    if (!p) return undefined;
    if (p.type === 'log') {
      return { kind: 'receipt', view: receiptCardView(p, options), actions: { onUndo: () => void undo.mutateAsync(id).catch(ignore) } };
    }
    const u = ui[id] ?? {};
    const canTweak = tweakable(p).length > 0;
    const actions: ProposalActions = {
      onApply: p.status === 'undone' ? () => again(id, true) : () => doApply(id),
      onTweak: canTweak ? () => set(id, { mode: 'tweaking', picks: {} }) : undefined,
      onPick: (row, label) => {
        const day = pickDay(p, row, label, opts.today);
        if (day) set(id, { ...u, mode: 'tweaking', picks: { ...u.picks, [row]: day }, refused: undefined });
      },
      onCancelTweak: () => set(id, undefined),
      onApplyTweak: () => {
        const ops = tweakedOps(p, u.picks ?? {});
        set(id, { ...u, mode: 'checking' });
        preview.mutateAsync({ id, ops }).then((pv) => {
          if (!pv.ok) return set(id, { ...u, mode: 'tweaking', refused: pv.error ?? 'That does not fit' });
          doApply(id, ops);
        }).catch(() => set(id, { ...u, mode: 'tweaking' }));
      },
      onUndo: () => void undo.mutateAsync(id).catch(ignore),
      onRecheck: () => again(id, false),
      // Still pending on the server when Apply never got through.
      onRetry: p.status === 'pending' ? () => doApply(id, u.ops) : () => again(id, true),
      onDismiss: p.status === 'pending' ? () => set(id, undefined) : () => void dismiss.mutateAsync(id).catch(ignore),
      onShow: () => again(id, false),
    };
    return { kind: 'proposal', view: proposalCardView(p, options, u), actions };
  };
  return { list, card };
}
