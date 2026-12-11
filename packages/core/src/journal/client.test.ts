import { expect, it } from 'vitest';
import { createApi, createJournalApi } from '../api/client';

const baseUrl = 'https://erid.test';

it('sends JSON for entry writes and multipart with the original photo bytes', async () => {
  const journal = createApi({
    baseUrl,
    fetch: async (input) => {
      const req = input as Request;
      if (req.method === 'PUT') {
        expect(req.url).toBe(`${baseUrl}/api/journal/days/2026-12-11/entry`);
        expect(req.headers.get('content-type')).toBe('application/json');
        expect(await req.json()).toEqual({ text: '' });
        return Response.json({ updated_at: 123 });
      }
      expect(req.url).toBe(`${baseUrl}/api/journal/photos`);
      expect(req.headers.get('content-type')).toMatch(/^multipart\/form-data; boundary=/);
      const photo = (await req.formData()).get('photo') as Blob;
      expect(photo.type).toBe('image/png');
      expect(await photo.text()).toBe('photo bytes');
      return Response.json({ id: 'id' }, { status: 201 });
    },
  }).journal;
  await expect(journal.saveEntry('2026-12-11', '')).resolves.toEqual({ updated_at: 123 });
  await expect(journal.uploadPhoto(new Blob(['photo bytes'], { type: 'image/png' }))).resolves.toEqual({ id: 'id' });
});

it('returns export bytes and keeps the API error shape for binary routes', async () => {
  const journal = createJournalApi({
    baseUrl,
    fetch: async (input) => {
      const req = input as Request;
      if (req.url.endsWith('/export.zip')) {
        return new Response('ZIP bytes', { headers: { 'Content-Type': 'application/zip' } });
      }
      return Response.json({ error: 'unauthorized', message: 'sign in first' }, { status: 401 });
    },
  });
  const archive = await journal.exportZip();
  expect(archive.type).toBe('application/zip');
  expect(await archive.text()).toBe('ZIP bytes');
  await expect(journal.photo('id')).rejects.toMatchObject({ code: 'unauthorized', status: 401 });
});
