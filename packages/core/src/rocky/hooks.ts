import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useCore } from '../context';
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
      onEvent: input.onEvent,
      signal: input.signal,
    }),
    onSettled: () => qc.invalidateQueries({ queryKey: chats }),
  });
  return { transcript, stream, stop };
}
