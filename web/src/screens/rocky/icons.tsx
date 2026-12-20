// Icons from the Rocky boards (24×24 grid, stroke currentColor).

type P = { size?: number };
const svg = (size: number, sw = 1.6) => ({
  width: size, height: size, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: sw,
  strokeLinecap: 'round' as const, strokeLinejoin: 'round' as const, 'aria-hidden': true,
});

export const ArrowLeft = ({ size = 24 }: P) => <svg {...svg(size)}><path d="M19 12H5M11 6l-6 6 6 6" /></svg>;
export const More = ({ size = 24 }: P) => (
  <svg {...svg(size)}><circle cx="5.5" cy="12" r="1.5" fill="currentColor" stroke="none" /><circle cx="12" cy="12" r="1.5" fill="currentColor" stroke="none" /><circle cx="18.5" cy="12" r="1.5" fill="currentColor" stroke="none" /></svg>
);
export const ChevronDown = ({ size = 14 }: P) => <svg {...svg(size)}><path d="M6 9l6 6 6-6" /></svg>;
export const ChevronRight = ({ size = 18 }: P) => <svg {...svg(size)}><path d="M9 5l7 7-7 7" /></svg>;
export const Send = ({ size = 22 }: P) => <svg {...svg(size)}><path d="M12 19V5M6 11l6-6 6 6" /></svg>;
export const Stop = ({ size = 18 }: P) => <svg {...svg(size)}><rect x="6.5" y="6.5" width="11" height="11" rx="2" fill="currentColor" /></svg>;
export const NewChat = ({ size = 18 }: P) => (
  <svg {...svg(size)}><path d="M12 4.5H6.5a2 2 0 00-2 2v11a2 2 0 002 2h11a2 2 0 002-2V12" /><path d="M17.6 3.9a1.6 1.6 0 012.3 2.3L12.6 13.5 9.5 14.5l1-3.1z" /></svg>
);
export const Pencil = ({ size = 20 }: P) => <svg {...svg(size)}><path d="M15.5 5.5l3 3L8.5 18.5l-4 1 1-4z" /></svg>;
export const Trash = ({ size = 18 }: P) => (
  <svg {...svg(size)}><path d="M4.5 7h15M9.5 7V4.8h5V7M6.5 7l.8 12.2h9.4L17.5 7M10.2 10.5v5.5M13.8 10.5v5.5" /></svg>
);
export const Lines = ({ size = 20 }: P) => <svg {...svg(size)}><path d="M5 6h14M5 10h14M5 14h9M5 18h6" /></svg>;
export const Info = ({ size = 16 }: P) => <svg {...svg(size)}><circle cx="12" cy="12" r="8.5" /><path d="M12 11v5M12 8h.01" /></svg>;
export const Lock = ({ size = 16 }: P) => <svg {...svg(size)}><rect x="5" y="10.5" width="14" height="9.5" rx="2" /><path d="M8 10.5V8a4 4 0 018 0v2.5" /></svg>;
export const Refresh = ({ size = 16 }: P) => <svg {...svg(size)}><path d="M19.5 12a7.5 7.5 0 11-2.2-5.3L19.5 9" /><path d="M19.5 4.5V9H15" /></svg>;
export const UndoMark = ({ size = 12 }: P) => <svg {...svg(size, 2.2)}><path d="M4.5 12a7.5 7.5 0 102.2-5.3L4.5 9" /><path d="M4.5 4.5V9H9" /></svg>;
export const Dash = ({ size = 12 }: P) => <svg {...svg(size, 2.2)}><path d="M7 12h10" /></svg>;
export const Tick = ({ size = 12 }: P) => <svg {...svg(size, 3)}><path d="M5 12.5l4.5 4.5L19 7.5" /></svg>;
/** Open the full chat page (the DesktopHome panel). */
export const Expand = ({ size = 20 }: P) => <svg {...svg(size)}><path d="M14 4.5h5.5V10M10 19.5H4.5V14M19.5 4.5 13.5 10.5M4.5 19.5l6-6" /></svg>;
