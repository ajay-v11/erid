import { useEffect, useRef, useState } from 'react';
import { formatJournalDate, formatJournalTime, journalDay, journalMoods, useMomentDraft, type Schemas } from '@erid/core';
import { journalPhotoTypes, prepareJournalPhoto } from '../../journalPhoto';
import { Camera, Close, Plus } from '../../ui/icons';
import { Alert } from '../../ui/parts';

export function MomentSheet({ day, onClose }: { day: Schemas['JournalDay']; onClose: () => void }) {
  const form = useMomentDraft(day);
  const dialog = useRef<HTMLDialogElement>(null);
  const textarea = useRef<HTMLTextAreaElement>(null);
  const camera = useRef<HTMLInputElement>(null);
  const library = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<File>();
  const [preview, setPreview] = useState('');
  const [preparing, setPreparing] = useState(false);
  const [photoError, setPhotoError] = useState('');
  const [openedAt] = useState(Date.now);
  const today = day.day === journalDay(openedAt, day.timezone);

  useEffect(() => {
    const element = dialog.current;
    element?.showModal();
    textarea.current?.focus();
    return () => element?.close();
  }, []);

  useEffect(() => {
    if (!file) {
      setPreview('');
      return;
    }
    const url = URL.createObjectURL(file);
    setPreview(url);
    return () => URL.revokeObjectURL(url);
  }, [file]);

  async function choose(image?: File) {
    if (!image) return;
    setPreparing(true);
    setPhotoError('');
    try {
      setFile(await prepareJournalPhoto(image));
    } catch {
      setPhotoError('Couldn’t open that photo. Choose a JPEG, PNG or WebP.');
    } finally {
      setPreparing(false);
    }
  }

  const blocked = form.busy || preparing;
  return (
    <dialog ref={dialog} className="j-sheet" aria-label="New moment"
      onCancel={(event) => { event.preventDefault(); if (!blocked) onClose(); }}
      onClick={(event) => {
        if (!blocked && event.target === event.currentTarget && event.clientY < event.currentTarget.getBoundingClientRect().top) onClose();
      }}>
      <form onSubmit={async (event) => {
        event.preventDefault();
        if (await form.save(file, file?.name)) onClose();
      }}>
        <div className="j-grip" aria-hidden="true" />
        <div className="j-sheet-head">
          <span className="label">New moment · {today ? `now · ${formatJournalTime(openedAt / 1000, day.timezone)}` : formatJournalDate(day.day, { day: 'numeric', month: 'short' })}</span>
          <button type="button" className="j-icon" aria-label="Close" disabled={blocked} onClick={onClose}><Close /></button>
        </div>
        <textarea ref={textarea} aria-label="One line about this moment" className="j-moment-text" placeholder="A line about right now" value={form.text}
          disabled={form.created || form.busy} onChange={(event) => form.changeText(event.target.value)} />
        <div className="mono j-meta j-character-count">{form.count} / 140</div>
        <div className="label j-photo-label">Photo</div>
        <input hidden type="file" ref={camera} accept={journalPhotoTypes} capture="environment" aria-label="Camera photo" onChange={(event) => {
          void choose(event.currentTarget.files?.[0]); event.currentTarget.value = '';
        }} />
        <input hidden type="file" ref={library} accept={journalPhotoTypes} aria-label="Photo from library" onChange={(event) => {
          void choose(event.currentTarget.files?.[0]); event.currentTarget.value = '';
        }} />
        <div className="j-photos">
          {file ? <>
            {preview && <img src={preview} alt="Selected photo" />}
            <button type="button" disabled={blocked || form.created} className="j-outline press" onClick={() => library.current?.click()}>Replace</button>
            <button type="button" disabled={blocked || form.created} className="j-text-button" onClick={() => { setFile(undefined); setPhotoError(''); }}>Remove</button>
          </> : <>
            <button type="button" disabled={blocked || form.created} className="j-photo-tile" aria-label="Open camera" onClick={() => camera.current?.click()}><Camera /></button>
            <button type="button" disabled={blocked || form.created} className="j-outline press" onClick={() => camera.current?.click()}>Take photo</button>
            <button type="button" disabled={blocked || form.created} className="j-outline press" onClick={() => library.current?.click()}>Library</button>
          </>}
        </div>
        <div className="label j-chip-label">Mood, if you like</div>
        <div className="j-chips j-moment-chips" role="group" aria-label="Mood word">
          {journalMoods.map(({ word }, index) => (
            <button key={word} type="button" disabled={form.busy} aria-pressed={form.mood === index}
              onClick={() => form.setMood(form.mood === index && !form.created ? undefined : index)}>{word}</button>
          ))}
        </div>
        {photoError && <Alert>{photoError}</Alert>}
        {form.error && <Alert>{form.error}</Alert>}
        <button className="btn btn-primary center press j-moment-save" disabled={blocked || (!form.text.trim() && !file)} type="submit">
          <Plus />{form.busy ? 'Saving…' : preparing ? 'Preparing photo…' : form.created ? 'Save mood' : 'Save moment'}
        </button>
      </form>
    </dialog>
  );
}
