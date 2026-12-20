// Design tokens as plain data, from the locked boards (THEMES) and
// DESIGN-SPEC-v4 §9. Web turns them into CSS variables; a React Native
// rewrite can use the same values.

export interface ThemeColors {
  bg: string;
  panel: string;
  panel2: string;
  line: string;
  lineHi: string;
  ink: string;
  ink2: string;
  muted: string;
  faint: string;
  btnBg: string;
  btnInk: string;
  accent: string;
  accentInk: string;
  accentSoft: string;
  gold: string;
  goldSoft: string;
  track: string;
  infoBg: string;
  infoInk: string;
  /** The over-budget bar (BudgetOver). */
  warn: string;
  warnInk: string;
  /** The border of the gold "can't undo" note. */
  goldLine: string;
  nav: string;
  /** Behind a bottom sheet, and the sheet itself (step 5 boards). */
  scrim: string;
  sheet: string;
}

export type ThemeName = 'dark' | 'light';

export const colors: Record<ThemeName, ThemeColors> = {
  dark: {
    bg: '#0D0D0E', panel: '#151516', panel2: '#1C1C1E', line: '#262628', lineHi: '#38383B',
    ink: '#F4F4F2', ink2: '#C9C9C6', muted: '#8C8C90', faint: '#5C5C60',
    btnBg: '#F4F4F2', btnInk: '#0D0D0E', accent: '#3DD27A', accentInk: '#0D0D0E',
    accentSoft: 'rgba(61,210,122,.12)', gold: '#D8AE62', goldSoft: 'rgba(216,174,98,.12)',
    track: '#232325', infoBg: '#1B2A55', infoInk: '#E6ECFF', nav: 'rgba(13,13,14,.86)',
    warn: '#3A2C14', warnInk: '#F4E6C8', goldLine: 'rgba(216,174,98,.45)', scrim: 'rgba(0,0,0,.62)', sheet: 'rgba(21,21,22,.96)',
  },
  light: {
    bg: '#F6F5F2', panel: '#FFFFFF', panel2: '#F0EFEB', line: '#E5E3DE', lineHi: '#D2D0CA',
    ink: '#111112', ink2: '#3A3A3C', muted: '#6B6B6F', faint: '#A3A3A7',
    btnBg: '#111112', btnInk: '#FFFFFF', accent: '#1F9D55', accentInk: '#FFFFFF',
    accentSoft: 'rgba(31,157,85,.10)', gold: '#A87B2E', goldSoft: 'rgba(168,123,46,.10)',
    track: '#E9E7E2', infoBg: '#E6ECFA', infoInk: '#1B2A55', nav: 'rgba(246,245,242,.88)',
    warn: '#F7EBD3', warnInk: '#3A2A0E', goldLine: 'rgba(168,123,46,.45)', scrim: 'rgba(17,17,18,.42)', sheet: 'rgba(255,255,255,.97)',
  },
};

/** Colours that don't change with the theme (the sky and text on it). */
export const fixed = {
  skyBlue: '#2E64C8',
  onSky: '#FFFFFF',
  onSkyShadow: 'rgba(0,0,0,.35)',
  qrInk: '#111112',
  qrPaper: '#FFFFFF',
} as const;

export const fonts = {
  serif: "'Gambetta', Georgia, serif",
  sans: "'General Sans', system-ui, sans-serif",
  mono: "'Geist Mono', ui-monospace, SFMono-Regular, Menlo, monospace",
} as const;

export interface TextStyle {
  family: keyof typeof fonts;
  size: number;
  lineHeight: number;
  weight: number;
  letterSpacing?: string;
  uppercase?: boolean;
  italic?: boolean;
}

export const type = {
  hero: { family: 'serif', size: 40, lineHeight: 44, weight: 500, letterSpacing: '-0.022em' },
  title: { family: 'serif', size: 28, lineHeight: 34, weight: 500, letterSpacing: '-0.022em' },
  brand: { family: 'serif', size: 22, lineHeight: 28, weight: 400 },
  quote: { family: 'serif', size: 19, lineHeight: 24, weight: 400, italic: true },
  body: { family: 'sans', size: 15, lineHeight: 22, weight: 400 },
  rowTitle: { family: 'sans', size: 15, lineHeight: 20, weight: 500 },
  meta: { family: 'sans', size: 13, lineHeight: 18, weight: 400 },
  alert: { family: 'sans', size: 14, lineHeight: 20, weight: 400 },
  button: { family: 'sans', size: 16, lineHeight: 20, weight: 500, letterSpacing: '.005em' },
  label: { family: 'sans', size: 12, lineHeight: 16, weight: 500, letterSpacing: '.08em', uppercase: true },
  code: { family: 'mono', size: 40, lineHeight: 44, weight: 500, letterSpacing: '.06em' },
  digit: { family: 'mono', size: 22, lineHeight: 28, weight: 500 },
  monoMeta: { family: 'mono', size: 12, lineHeight: 16, weight: 500 },
} as const satisfies Record<string, TextStyle>;

/** Strict 4px grid (DESIGN-SPEC-v4 §9, compact). */
export const space = {
  statusBar: 52,
  topBar: 56,
  side: 20,
  bottom: 34,
  section: 32,
  labelGap: 12,
  panelPad: 16,
  titleGap: 4,
  titleToContent: 24,
} as const;

export const radius = {
  panel: 12,
  button: 10,
  field: 10,
  tile: 8,
  chip: 8,
  bar: 2,
} as const;

export const size = {
  button: 52,
  field: 52,
  ghostButton: 44,
  row: 56,
  tile: 40,
  digitWidth: 50,
  tapTarget: 44,
  /** Desktop sign-in switches on at this width. */
  desktopMin: 1024,
} as const;

/** CSS custom properties for one theme, e.g. { '--bg': '#0D0D0E' }. */
export function cssVariables(theme: ThemeName): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(colors[theme])) {
    out['--' + k.replace(/[A-Z]/g, (c) => '-' + c.toLowerCase())] = v;
  }
  return out;
}
