/** Brand mark: three hexagonal columns (hexagonal prisms) of different height
 * (same drawing as favicon, app icon and login theme). */
export function GrismaMark({ size = 28 }: { size?: number }) {
  // Each column: a flattened hexagon as top face and a front face below it.
  // Each column: hexagonal top face and three visible side faces, shaded
  // as on the favicon and the login page (current text colour).
  const saeule = (x: number, top: number) => (
    <g key={x}>
      <path
        d={`M${x} ${top + 1.5} L${x + 2.5} ${top} L${x + 5.5} ${top} L${x + 8} ${top + 1.5} L${x + 5.5} ${top + 3} L${x + 2.5} ${top + 3} Z`}
        fill="currentColor"
        opacity="0.45"
      />
      <path
        d={`M${x} ${top + 1.5} L${x + 2.5} ${top + 3} L${x + 2.5} 30 L${x} 30 Z`}
        fill="currentColor"
        opacity="0.8"
      />
      <path
        d={`M${x + 2.5} ${top + 3} L${x + 5.5} ${top + 3} L${x + 5.5} 30 L${x + 2.5} 30 Z`}
        fill="currentColor"
      />
      <path
        d={`M${x + 5.5} ${top + 3} L${x + 8} ${top + 1.5} L${x + 8} 30 L${x + 5.5} 30 Z`}
        fill="currentColor"
        opacity="0.6"
      />
    </g>
  );
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 32 32"
      aria-hidden="true"
      focusable="false"
    >
      {saeule(2, 10)}
      {saeule(12, 3)}
      {saeule(22, 14)}
    </svg>
  );
}
