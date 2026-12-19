// How a goal looks: its colour token, icon and texture, and which flavour of
// the goal detail screen it gets. Plain data, so a React Native client can
// reuse it. Colours come from the locked boards (Plans, GoalDSA, FirstGoals).

import type { ThemeName } from '../../../tokens';
import type { Schemas } from '../../../api/client';

type Goal = Schemas['PlansGoal'];

/** The goal colours the boards use, per theme. A goal stores the token name. */
export const goalColours = {
  dsa: { dark: '#A096FF', light: '#6C5CE7' },
  fit: { dark: '#FF8F66', light: '#E0603A' },
  life: { dark: '#6FA8FF', light: '#2F6FD6' },
  gold: { dark: '#D8AE62', light: '#A87B2E' },
  muted: { dark: '#8C8C90', light: '#6B6B6F' },
} as const satisfies Record<string, Record<ThemeName, string>>;

export type GoalColour = keyof typeof goalColours;
export const goalColourNames = Object.keys(goalColours) as GoalColour[];

/** Spoken names for the colour picker. */
export const goalColourLabels: Record<GoalColour, string> = {
  dsa: 'Violet', fit: 'Coral', life: 'Blue', gold: 'Gold', muted: 'Grey',
};

/** A stored colour as a token; hex colours from older data pass through as-is. */
export function goalColourToken(colour: string): GoalColour | undefined {
  return (goalColourNames as string[]).includes(colour) ? colour as GoalColour : undefined;
}

/** The CSS value for a goal colour: a theme variable for tokens, the raw hex otherwise. */
export function goalColourCss(colour: string): string {
  const token = goalColourToken(colour);
  if (token) return `var(--goal-${token})`;
  return /^#[0-9a-f]{3,8}$/i.test(colour) ? colour : 'var(--goal-muted)';
}

/** CSS variables for the goal colours in one theme: { '--goal-dsa': '#A096FF', … }. */
export function goalColourVariables(theme: ThemeName): Record<string, string> {
  const out: Record<string, string> = {};
  for (const name of goalColourNames) out[`--goal-${name}`] = goalColours[name][theme];
  return out;
}

/** Goal icons drawn on the boards. */
export const goalIcons = ['graph', 'dumbbell', 'book', 'pen', 'spark'] as const;
export type GoalIcon = typeof goalIcons[number];
export const goalIconLabels: Record<GoalIcon, string> = {
  graph: 'Graph', dumbbell: 'Dumbbell', book: 'Book', pen: 'Pen', spark: 'Spark',
};

export function goalIcon(icon: string): GoalIcon {
  return (goalIcons as readonly string[]).includes(icon) ? icon as GoalIcon : 'spark';
}

/**
 * Two flavours of goal detail: a roadmap you work through (GoalDSA) or
 * repeating sessions against a weekly count (GoalFitness). The goal record
 * has no kind, so the icon decides: the dumbbell means sessions.
 */
export type GoalFlavour = 'roadmap' | 'sessions';
export function goalFlavour(goal: Pick<Goal, 'icon'>): GoalFlavour {
  return goalIcon(goal.icon) === 'dumbbell' ? 'sessions' : 'roadmap';
}

/** The silk texture behind a goal's hero card. */
export type GoalTexture = 'green' | 'violet' | 'orange';
export function goalTexture(colour: string): GoalTexture {
  const token = goalColourToken(colour);
  if (token === 'dsa' || token === 'life') return 'violet';
  if (token === 'fit' || token === 'gold') return 'orange';
  return 'green';
}

/** The word for one unit of work on a goal: '2 problems', '3 sessions'. */
export function goalUnitNoun(goal: Pick<Goal, 'icon'>, count: number): string {
  const nouns: Record<GoalIcon, [string, string]> = {
    graph: ['problem', 'problems'], dumbbell: ['session', 'sessions'], book: ['chapter', 'chapters'],
    pen: ['piece', 'pieces'], spark: ['unit', 'units'],
  };
  const [one, many] = nouns[goalIcon(goal.icon)];
  return count === 1 ? one : many;
}

/** FirstGoals: the goal areas offered on first run. Custom asks for a name. */export interface GoalPreset {
  key: 'dsa' | 'fitness' | 'reading' | 'writing' | 'custom';
  name: string;
  meta: string;
  colour: GoalColour;
  icon: GoalIcon;
}

export const goalPresets: GoalPreset[] = [
  { key: 'dsa', name: 'DSA prep', meta: 'Roadmap, problems, revision', colour: 'dsa', icon: 'graph' },
  { key: 'fitness', name: 'Fitness', meta: 'Gym, running, steady movement', colour: 'fit', icon: 'dumbbell' },
  { key: 'reading', name: 'Reading', meta: 'Books and daily pages', colour: 'life', icon: 'book' },
  { key: 'writing', name: 'Writing', meta: 'Journal, essays, notes', colour: 'gold', icon: 'pen' },
  { key: 'custom', name: 'Custom', meta: 'Something of your own', colour: 'muted', icon: 'spark' },
];

export const firstGoalsMax = 3;
export const firstPhaseLengths = [4, 8, 12] as const;

/** Toggles one area, keeping at most three picked. */
export function toggleGoalArea(picked: GoalPreset['key'][], key: GoalPreset['key']): GoalPreset['key'][] {
  if (picked.includes(key)) return picked.filter((k) => k !== key);
  if (picked.length >= firstGoalsMax) return picked;
  return [...picked, key];
}

/** Goal input for a preset; trims and validates a goal name. */
export function goalInputFromPreset(preset: GoalPreset, order: number): Schemas['PlansGoalInput'] {
  return { name: preset.name, colour: preset.colour, icon: preset.icon, order, archived: false };
}

/**
 * The presets still to create on first run. A name that is already there is
 * skipped, so retrying after a failed save never duplicates a goal.
 */
export function missingGoalPresets(picked: GoalPreset['key'][], existing: Pick<Goal, 'name'>[]): GoalPreset[] {
  const names = new Set(existing.map(({ name }) => name.trim().toLowerCase()));
  return goalPresets.filter((preset) =>
    picked.includes(preset.key) && preset.key !== 'custom' && !names.has(preset.name.toLowerCase()));
}

export function goalNameError(name: string): string | undefined {
  const n = name.trim();
  if (!n) return 'Give it a name.';
  if (n.length > 120) return 'Keep the name under 120 characters.';
  return undefined;
}
