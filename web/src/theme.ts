import { cssVariables } from '@erid/core';

// Turns the core colour tokens into CSS variables: dark by default, light
// when the system asks for it. (style-src allows inline styles.)
export function installTheme() {
  const block = (vars: Record<string, string>) =>
    Object.entries(vars)
      .map(([k, v]) => `${k}:${v};`)
      .join('');
  const css =
    `:root{color-scheme:dark;${block(cssVariables('dark'))}}` +
    `@media (prefers-color-scheme: light){:root{color-scheme:light;${block(cssVariables('light'))}}}`;
  const el = document.createElement('style');
  el.dataset.erid = 'theme';
  el.textContent = css;
  document.head.appendChild(el);
}
