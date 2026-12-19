// Glyphs drawn on the Home, TaskSheet and QuickAdd boards that the shared icon set lacks.
// Goal tiles use Plans' GoalGlyph, so Home and Plans draw the same stored icon.

const base = { fill: 'none', stroke: 'currentColor', strokeWidth: 1.6, strokeLinecap: 'round', strokeLinejoin: 'round', 'aria-hidden': true } as const;

export const CalendarGlyph = ({ size = 16 }: { size?: number }) => (
  <svg width={size} height={size} viewBox="0 0 24 24" {...base}><rect x="4" y="5.5" width="16" height="14" rx="2" /><path d="M4 10h16M8.5 3.5v4M15.5 3.5v4" /></svg>
);
export const ClockGlyph = ({ size = 16 }: { size?: number }) => (
  <svg width={size} height={size} viewBox="0 0 24 24" {...base}><circle cx="12" cy="12" r="8.5" /><path d="M12 7.5V12l3 2" /></svg>
);
export const HashGlyph = ({ size = 16 }: { size?: number }) => (
  <svg width={size} height={size} viewBox="0 0 24 24" {...base}><path d="M9 4 7 20M17 4l-2 16M4.5 9h15M4 15h15" /></svg>
);
export const CheckGlyph = ({ size = 12, width = 3 }: { size?: number; width?: number }) => (
  <svg width={size} height={size} viewBox="0 0 24 24" {...base} strokeWidth={width}><path d="M5 12.5l4.5 4.5L19 7.5" /></svg>
);
