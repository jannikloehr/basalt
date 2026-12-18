import { useId } from "react";

/** Brand mark: a shield made of four blocks (Bausteine), in the current
 * text colour with four shades (same drawing as favicon, app icon and
 * login theme). */
export function GrismaMark({ size = 28 }: { size?: number }) {
  const clip = useId();
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 32 32"
      aria-hidden="true"
      focusable="false"
    >
      <defs>
        <clipPath id={clip}>
          <path d="M16 2L28 6V15C28 22.5 22.8 27.6 16 30C9.2 27.6 4 22.5 4 15V6Z" />
        </clipPath>
      </defs>
      <g clipPath={`url(#${clip})`} fill="currentColor">
        <path d="M0 0H15V13.5H0Z" opacity="0.8" />
        <path d="M17 0H32V13.5H17Z" opacity="0.45" />
        <path d="M0 15.5H15V32H0Z" />
        <path d="M17 15.5H32V32H17Z" opacity="0.6" />
      </g>
    </svg>
  );
}
