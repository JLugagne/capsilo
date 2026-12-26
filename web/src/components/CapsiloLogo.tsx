export function CapsiloLogo({ size = 26 }: { size?: number }) {
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 64 64"
      width={size}
      height={size}
      fill="none"
      aria-hidden="true"
      className="capsilo-logo"
    >
      <path
        d="M 12 44.5 V 26 A 20 20 0 0 1 52 26 V 44.5"
        stroke="currentColor"
        strokeWidth="4.8"
        strokeLinecap="round"
      />
      <rect x="23" y="18" width="18" height="6.8" rx="3.4" className="capsilo-logo-blue" />
      <rect x="19" y="28.2" width="16.5" height="6.8" rx="3.4" fill="currentColor" />
      <circle cx="41.6" cy="31.6" r="3.4" className="capsilo-logo-amber" />
      <rect x="19" y="38.4" width="26" height="6.8" rx="3.4" className="capsilo-logo-base" />
      <rect x="8" y="51.5" width="48" height="5.5" rx="2.75" fill="currentColor" />
    </svg>
  );
}
