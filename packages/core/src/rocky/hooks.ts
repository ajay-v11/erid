import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { isApiError, type Schemas } from '../api/client';
import { useCore } from '../context';
import { applyRockyEvent, refreshModules, rockyKeys, upsertProposal, type RockyProposal } from './proposals';
import { followRocky, type RockyEvent } from './stream';

const chats = ['rocky', 'chats'] as const;
const persona = ['rocky', 'persona'] as const;

export function useRockyStatus() {
  const { api: { rocky } } = useCore();
  return useQuery({ queryKey: ['rocky', 'status'], queryFn: rocky.status });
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

export function useRockyChats() {
  const { api: { rocky } } = useCore();
  const qc = useQueryClient();
  const list = useQuery({ queryKey: chats, queryFn: rocky.chats });
  const create = useMutation({
    mutationFn: rocky.create,
    onSuccess: () => qc.invalidateQueries({ queryKey: chats, exact: true }),
  });
  return { list, create };
}

type Follow = { onEvent: (event: RockyEvent) => void; signal?: AbortSignal };

export function useRockyChat(id: number) {
  const { api: { rocky } } = useCore();
  const qc = useQueryClient();
  const transcript = useQuery({ queryKey: [...chats, id], queryFn: () => rocky.chat(id) });
  const stop = useMutation({ mutationFn: () => rocky.stop(id) });
  // Cards arrive with their receipt events; logs changed Planning or the
  // Journal, so those refetch once the turn is done. One tracker per stream.
  const track = (onEvent: Follow['onEvent']) => {
    let changed = false;
    return (event: RockyEvent) => {
      if (applyRockyEvent(qc, id, event)) changed = true;
      if (event.type === 'done' && changed) {
        changed = false;
        void refreshModules(qc);
      }
      onEvent(event);
    };
  };
  // Never retry a POST. A cut stream resumes by sequence instead (bounded
  // retries with backoff); a server restart reloads the transcript.
  const stream = useMutation({
    retry: false,
    mutationFn: (input: Follow & ({ text: string } | { after: number; epoch?: string })) => followRocky({
      open: () => 'text' in input
        ? rocky.send(id, input.text, input.signal)
        : rocky.live(id, input.after, input.signal, input.epoch),
      follow: !('text' in input),
      ...('text' in input ? {} : { after: input.after, epoch: input.epoch }),
      resume: (after, epoch) => rocky.live(id, after, input.signal, epoch),
      reload: async () => {
        const fresh = await rocky.chat(id);
        qc.setQueryData([...chats, id], fresh);
        return fresh;
      },
      onEvent: track(input.onEvent),
      signal: input.signal,
    }),
    onSettled: () => qc.invalidateQueries({ queryKey: chats }),
  });
  return { transcript, stream, stop };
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
export function useRockyProposals(chatId: number) {
  const { api: { rocky } } = useCore();
  const qc = useQueryClient();
  const key = rockyKeys.proposals(chatId);
  const list = useQuery({ queryKey: key, queryFn: () => rocky.proposals(chatId) });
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
