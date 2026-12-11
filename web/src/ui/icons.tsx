// Icons from the locked boards (24×24 grid, stroke currentColor).

type P = { size?: number };
const base = (size: number, sw = 1.6) => ({
  width: size,
  height: size,
  viewBox: '0 0 24 24',
  fill: 'none',
  stroke: 'currentColor',
  strokeWidth: sw,
  strokeLinecap: 'round' as const,
  strokeLinejoin: 'round' as const,
  'aria-hidden': true,
});

export const Mark = ({ size = 20 }: P) => (
  <svg {...base(size)}>
    <path d="M12.0 9.4 16.4 11.5 17.5 16.2 14.4 20.0 9.6 20.0 6.5 16.2 7.6 11.5z" />
    <path d="M8.2 11.6 12 15.4l4.6-2.2M12 15.4l-1.6 5" />
    <path d="M3 13.5a9 9 0 0 1 18 0" />
    <circle cx="12" cy="4.5" r="1.4" fill="currentColor" stroke="none" />
  </svg>
);

export const Fingerprint = ({ size = 22 }: P) => (
  <svg {...base(size)}>
    <path d="M4.5 9A8.5 8.5 0 0 1 18.8 5.8" />
    <path d="M6.2 18.4c.5-1.4.8-3 .8-4.9v-1A5 5 0 0 1 15.6 9" />
    <path d="M12 12.5v1a14 14 0 0 1-1.6 6.6" />
    <path d="M9.3 12.4a2.7 2.7 0 0 1 5.4.1v1c0 2.2-.3 4.3-1 6.2" />
    <path d="M17.4 11.2c.1.4.1.8.1 1.3v1c0 1.6-.2 3.1-.5 4.5" />
    <path d="M20 9.5c.3.9.5 1.9.5 3" />
  </svg>
);

export const Key = ({ size = 20 }: P) => (
  <svg {...base(size)}>
    <circle cx="8" cy="15" r="4" />
    <path d="M11 12l8-8M16 7l2 2M14 9l2 2" />
  </svg>
);

export const ChevronRight = ({ size = 20 }: P) => (
  <svg {...base(size, 1.8)}>
    <path d="M9 5l7 7-7 7" />
  </svg>
);

export const ChevronLeft = ({ size = 24 }: P) => (
  <svg {...base(size)}>
    <path d="M15 5l-7 7 7 7" />
  </svg>
);

export const Eye = ({ size = 20, off = false }: P & { off?: boolean }) => (
  <svg {...base(size)}>
    <path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z" />
    <circle cx="12" cy="12" r="3" />
    {off && <path d="M4 20 20 4" />}
  </svg>
);

export const Info = ({ size = 18 }: P) => (
  <svg {...base(size)}>
    <circle cx="12" cy="12" r="9" />
    <path d="M12 11v5M12 8h.01" />
  </svg>
);

export const Check = ({ size = 18 }: P) => (
  <svg {...base(size, 1.8)}>
    <path d="M5 12.5l4.5 4.5L19 7.5" />
  </svg>
);

export const Terminal = ({ size = 20 }: P) => (
  <svg {...base(size)}>
    <rect x="3" y="4.5" width="18" height="15" rx="2" />
    <path d="M7 10l3 2.5L7 15M12.5 15H17" />
  </svg>
);

export const Copy = ({ size = 18 }: P) => (
  <svg {...base(size)}>
    <rect x="8.5" y="8.5" width="11" height="11" rx="2" />
    <path d="M15.5 8.5V6a1.5 1.5 0 0 0-1.5-1.5H6A1.5 1.5 0 0 0 4.5 6v8A1.5 1.5 0 0 0 6 15.5h2.5" />
  </svg>
);

export const Phone = ({ size = 20 }: P) => (
  <svg {...base(size)}>
    <rect x="7" y="2.5" width="10" height="19" rx="2.5" />
    <path d="M11 18.5h2" />
  </svg>
);

export const Laptop = ({ size = 20 }: P) => (
  <svg {...base(size)}>
    <rect x="4.5" y="5" width="15" height="10.5" rx="1.5" />
    <path d="M2.5 19h19" />
  </svg>
);

export const Shield = ({ size = 20 }: P) => (
  <svg {...base(size)}>
    <path d="M12 3l7 3v5.5c0 4.4-3 8-7 9.5-4-1.5-7-5.1-7-9.5V6z" />
    <path d="M9.5 12l2 2 3.5-4" />
  </svg>
);
