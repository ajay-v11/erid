import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useCore } from '../context';
import type { RockyEvent } from './stream';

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
  // Never retry a POST. A dropped connection can resume by sequence instead.
  const stream = useMutation({
    retry: false,
    mutationFn: async (input: Follow & ({ text: string } | { after: number })) => {
      const events = 'text' in input
        ? rocky.send(id, input.text, input.signal)
        : rocky.live(id, input.after, input.signal);
      for await (const event of events) input.onEvent(event);
    },
    onSettled: () => qc.invalidateQueries({ queryKey: chats }),
  });
  return { transcript, stream, stop };
}
