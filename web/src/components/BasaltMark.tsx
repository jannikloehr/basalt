/** Brand mark: three basalt columns (hexagonal prisms) of different height. */
export function BasaltMark({ size = 28 }: { size?: number }) {
  // Each column: a flattened hexagon as top face and a front face below it.
  const saeule = (x: number, top: number) => (
    <g key={x}>
      <path
        d={`M${x} ${top + 1.5} L${x + 2.5} ${top} L${x + 5.5} ${top} L${x + 8} ${top + 1.5} L${x + 5.5} ${top + 3} L${x + 2.5} ${top + 3} Z`}
        fill="currentColor"
        opacity="0.55"
      />
      <path
        d={`M${x} ${top + 1.5} L${x + 2.5} ${top + 3} L${x + 5.5} ${top + 3} L${x + 8} ${top + 1.5} L${x + 8} 30 L${x} 30 Z`}
        fill="currentColor"
      />
      <path
        d={`M${x + 2.5} ${top + 3} L${x + 2.5} 30 M${x + 5.5} ${top + 3} L${x + 5.5} 30`}
        stroke="var(--mantine-color-body)"
        strokeWidth="0.6"
        opacity="0.5"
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
