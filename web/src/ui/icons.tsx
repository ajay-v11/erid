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

export const TodayIcon = ({ size = 24 }: P) => (
  <svg {...base(size)}><circle cx="12" cy="12" r="8.5" /><path d="M8.2 12.4l2.6 2.6 5-5.4" /></svg>
);
export const PlansIcon = ({ size = 24 }: P) => (
  <svg {...base(size)}><path d="M4 6.5h16M4 12h16M4 17.5h10" /></svg>
);
export const RockyIcon = ({ size = 24 }: P) => (
  <svg {...base(size)}><path d="M6 5h12l3 4.5-2.5 6.5H11l-4 3.5v-3.5H5.5L3 9.5zM9 10.5h.01m3 0h.01m3 0h.01" /></svg>
);
export const Book = ({ size = 24 }: P) => (
  <svg {...base(size)}><path d="M12 6.5C10 5 7 4.6 4 5v13c3-.4 6 0 8 1.5 2-1.5 5-1.9 8-1.5V5c-3-.4-6 0-8 1.5zM12 6.5v13" /></svg>
);
export const Profile = ({ size = 24 }: P) => (
  <svg {...base(size)}><circle cx="12" cy="8.5" r="3.6" /><path d="M4.8 20c.6-3.6 3.6-5.6 7.2-5.6s6.6 2 7.2 5.6" /></svg>
);
export const Pen = ({ size = 20 }: P) => (
  <svg {...base(size)}><path d="M4 20l1-4L16.5 4.5a2.1 2.1 0 0 1 3 3L8 19z" /></svg>
);
export const Plus = ({ size = 18 }: P) => (
  <svg {...base(size, 1.8)}><path d="M12 5v14M5 12h14" /></svg>
);
export const Close = ({ size = 20 }: P) => (
  <svg {...base(size)}><path d="M6 6l12 12M18 6L6 18" /></svg>
);
export const Search = ({ size = 18 }: P) => (
  <svg {...base(size, 1.7)}><circle cx="11" cy="11" r="6" /><path d="m16 16 4 4" /></svg>
);
export const Camera = ({ size = 22 }: P) => (
  <svg {...base(size)}><path d="M4 7h4l2-3h4l2 3h4a1 1 0 0 1 1 1v11H3V8a1 1 0 0 1 1-1z" /><circle cx="12" cy="13" r="3" /></svg>
);
export const BulletList = ({ size = 22 }: P) => (
  <svg {...base(size)}><path d="M5 7h.01m0 5h.01m0 5h.01M10 7h10m-10 5h10m-10 5h10" /></svg>
);
export const Clock = ({ size = 18 }: P) => (
  <svg {...base(size)}><circle cx="12" cy="12" r="8.5" /><path d="M12 7.5v5l3 2" /></svg>
);
export const SettingsIcon = ({ size = 24 }: P) => (
  <svg {...base(size)}><path d="M4 7h9M17 7h3M4 17h3M11 17h9" /><circle cx="15" cy="7" r="2" /><circle cx="9" cy="17" r="2" /></svg>
);
