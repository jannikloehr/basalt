import type { KeyboardEvent } from "react";

/**
 * Props for a table row that opens details: reachable by Tab, activated by
 * Enter or Space, announced as clickable.
 */
export function zeileOeffnet(oeffnen: () => void) {
  return {
    className: "clickable-row",
    tabIndex: 0,
    onClick: oeffnen,
    onKeyDown: (e: KeyboardEvent) => {
      if (e.key === "Enter" || e.key === " ") {
        e.preventDefault();
        oeffnen();
      }
    },
  };
}
