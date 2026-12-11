import { describe, expect, it } from 'vitest';
import { formatJournalSelection, parseJournalMarkdown } from './markdown';

describe('journal Markdown', () => {
  it('parses headings, paragraphs, emphasis and both lists', () => {
    expect(parseJournalMarkdown('# Day\r\n\r\nA **good** walk, *slowly*.\nThen tea.\n\n- Tea\n- Cake\n\n3. Home')).toEqual([
      { kind: 'heading', level: 1, runs: [{ text: 'Day' }] },
      { kind: 'paragraph', runs: [
        { text: 'A ' }, { text: 'good', style: 'bold' }, { text: ' walk, ' },
        { text: 'slowly', style: 'italic' }, { text: '. Then tea.' },
      ] },
      { kind: 'list', ordered: false, start: 1, items: [[{ text: 'Tea' }], [{ text: 'Cake' }]] },
      { kind: 'list', ordered: true, start: 3, items: [[{ text: 'Home' }]] },
    ]);
  });

  it('keeps HTML, entities, event attributes and executable URLs inert as text', () => {
    const payload = '<script>alert(1)</script> <img src=x onerror=alert(1)> [link](javascript:alert(1)) &lt;svg&gt;';
    expect(parseJournalMarkdown(`${payload}\n\n- **<svg onload=alert(1)>**`)).toEqual([
      { kind: 'paragraph', runs: [{ text: payload }] },
      { kind: 'list', ordered: false, start: 1, items: [[{ text: '<svg onload=alert(1)>', style: 'bold' }]] },
    ]);
  });

  it('only treats underscores at word boundaries as emphasis', () => {
    expect(parseJournalMarkdown('snake_case_name déjà_vu_ (_still_) and __strong__')).toEqual([
      { kind: 'paragraph', runs: [
        { text: 'snake_case_name déjà_vu_ (' }, { text: 'still', style: 'italic' },
        { text: ') and ' }, { text: 'strong', style: 'bold' },
      ] },
    ]);
  });

  it('renders triple asterisks as bold and italic together', () => {
    expect(parseJournalMarkdown('- ***x*** and **y**')).toEqual([
      { kind: 'list', ordered: false, start: 1, items: [[
        { text: 'x', style: 'boldItalic' }, { text: ' and ' }, { text: 'y', style: 'bold' },
      ]] },
    ]);
  });

  it('formats the selected text or the selected lines', () => {
    expect(formatJournalSelection('two words', 4, 9, 'bold')).toEqual({ text: 'two **words**', start: 6, end: 11 });
    expect(formatJournalSelection('tea\ncake\nwalk', 1, 9, 'list').text).toBe('- tea\n- cake\nwalk');
  });
});
