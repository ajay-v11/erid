import { useCallback, useEffect, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { isApiError, type Schemas } from '../api/client';
import { useCore } from '../context';
import { cacheRockyEvent, refreshModules, rockyKeys, upsertProposal, type RockyProposal } from './proposals';
import { followRocky, IncompleteStream } from './stream';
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
export function useRockyConversation(id: number | undefined, opts: { onCreated?: (id: number) => void } = {}) {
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
        const chat = await rocky.create();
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
  }, [chatId, follow, offCheck, qc, rocky, transcript.data]);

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
