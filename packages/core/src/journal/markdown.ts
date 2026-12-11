export type JournalRun = { text: string; style?: 'bold' | 'italic' | 'boldItalic' };
export type JournalBlock =
  | { kind: 'paragraph'; runs: JournalRun[] }
  | { kind: 'heading'; level: number; runs: JournalRun[] }
  | { kind: 'list'; ordered: boolean; start: number; items: JournalRun[][] };

function inline(text: string): JournalRun[] {
  const runs: JournalRun[] = [];
  // Underscores cannot open or close inside a word (including Unicode words).
  const emphasis = /(?<!\*)(\*{1,3})(?!\*)([^\n]+?)\1(?!\*)|(?<![\p{L}\p{M}\p{N}_])(_{1,3})(?!_)([^\n]+?)\3(?![\p{L}\p{M}\p{N}_])/gu;
  const styles = ['italic', 'bold', 'boldItalic'] as const;
  let offset = 0;
  for (const match of text.matchAll(emphasis)) {
    if (offset < match.index) runs.push({ text: text.slice(offset, match.index) });
    const marker = match[1] ?? match[3]!;
    runs.push({ text: match[2] ?? match[4]!, style: styles[marker.length - 1] });
    offset = match.index + match[0].length;
  }
  if (offset < text.length) runs.push({ text: text.slice(offset) });
  return runs;
}

/** Parse the journal subset into text and a fixed set of semantic nodes. */
export function parseJournalMarkdown(text: string): JournalBlock[] {
  const blocks: JournalBlock[] = [];
  let paragraph: string[] = [];
  let list: Extract<JournalBlock, { kind: 'list' }> | undefined;
  function finishParagraph() {
    if (paragraph.length) blocks.push({ kind: 'paragraph', runs: inline(paragraph.join(' ')) });
    paragraph = [];
  }
  for (const line of text.replace(/\r\n?/g, '\n').split('\n')) {
    const heading = /^(#{1,6})[ \t]+(.+)$/.exec(line);
    const item = /^(?:[-+*]|(\d{1,9})\.)[ \t]+(.+)$/.exec(line);
    if (item) {
      finishParagraph();
      const ordered = item[1] !== undefined;
      if (!list || list.ordered !== ordered) {
        list = { kind: 'list', ordered, start: ordered ? Number(item[1]) : 1, items: [] };
        blocks.push(list);
      }
      list.items.push(inline(item[2] ?? ''));
      continue;
    }
    list = undefined;
    if (heading) {
      finishParagraph();
      blocks.push({ kind: 'heading', level: heading[1]?.length ?? 1, runs: inline(heading[2] ?? '') });
    } else if (line.trim()) {
      paragraph.push(line.trim());
    } else {
      finishParagraph();
    }
  }
  finishParagraph();
  return blocks;
}

export function formatJournalSelection(text: string, start: number, end: number, format: 'bold' | 'italic' | 'list') {
  if (format === 'list') {
    const lineStart = start === 0 ? 0 : text.lastIndexOf('\n', start - 1) + 1;
    const selectionEnd = end > start && text[end - 1] === '\n' ? end - 1 : end;
    const nextLine = text.indexOf('\n', selectionEnd);
    const lineEnd = nextLine < 0 ? text.length : nextLine;
    const lines = text.slice(lineStart, lineEnd).split('\n');
    const allBullets = lines.every((line) => line.startsWith('- '));
    const replacement = lines.map((line) => allBullets ? line.slice(2) : line.startsWith('- ') ? line : `- ${line}`).join('\n');
    return {
      text: text.slice(0, lineStart) + replacement + text.slice(lineEnd),
      start: start === end ? lineStart + replacement.length : lineStart,
      end: lineStart + replacement.length,
    };
  }
  const marker = format === 'bold' ? '**' : '*';
  return {
    text: text.slice(0, start) + marker + text.slice(start, end) + marker + text.slice(end),
    start: start + marker.length,
    end: end + marker.length,
  };
}
