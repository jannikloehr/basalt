import i18n from "i18next";
import { Badge, createTheme, type MantineColorsTuple } from "@mantine/core";

// Basalt design tokens.
// Feldspat: the accent, a mineral of basalt. Kept away from the status
// colours (green/yellow/red), which carry meaning in an ISMS.
const feldspat: MantineColorsTuple = [
  "#e8f1f6",
  "#cfe0ea",
  "#a3c4d6",
  "#74a6c1",
  "#4e8daf",
  "#3a7da0",
  "#2b6787",
  "#235670",
  "#1b455a",
  "#133444",
];

// Basalt: cool blue-grey surfaces for dark mode. dark[0] text, dark[2]
// secondary text (6:1 on dark[8]), dark[4] borders, dark[7] surfaces,
// dark[8] page.
const basalt: MantineColorsTuple = [
  "#d9dfe4",
  "#b8c1c9",
  "#96a2ad",
  "#6f7c88",
  "#46525d",
  "#36414b",
  "#2a333c",
  "#20272e",
  "#1a2026",
  "#13181d",
];

// Accessible name of the close button of modals and drawers; a getter so
// the current language is used when the props are merged at render time.
const schliessen = {
  get "aria-label"() {
    return i18n.t("Schließen");
  },
};

export const theme = createTheme({
  primaryColor: "brand",
  colors: { brand: feldspat, dark: basalt },
  primaryShade: { light: 6, dark: 5 },
  black: "#1f262d",
  // The family follows the personal setting (lib/darstellung.ts).
  fontFamily: "var(--basalt-font)",
  fontFamilyMonospace:
    "'Atkinson Hyperlegible Mono Variable', 'Atkinson Hyperlegible Mono', ui-monospace, monospace",
  headings: {
    // The family follows the personal setting (lib/darstellung.ts).
    fontFamily: "var(--basalt-font)",
    fontWeight: "700",
    sizes: {
      h1: { fontSize: "1.875rem", lineHeight: "1.2" },
      h2: { fontSize: "1.5rem", lineHeight: "1.25" },
      h3: { fontSize: "1.25rem", lineHeight: "1.3" },
      h4: { fontSize: "1.0625rem", lineHeight: "1.35" },
      h5: { fontSize: "1rem", lineHeight: "1.4" },
    },
  },
  // Radius follows hierarchy: surfaces 6, controls 4.
  defaultRadius: "sm",
  radius: { xs: "2px", sm: "4px", md: "6px", lg: "8px", xl: "12px" },
  focusRing: "auto",
  // Filled badges/buttons pick black or white text for at least 4.5:1.
  autoContrast: true,
  luminanceThreshold: 0.2,
  cursorType: "pointer",
  components: {
    Card: {
      defaultProps: {
        withBorder: true,
        radius: "md",
        padding: "lg",
        shadow: "none",
      },
    },
    Paper: { defaultProps: { radius: "md" } },
    Button: { defaultProps: { radius: "sm" } },
    Badge: Badge.extend({
      defaultProps: { radius: "sm", tt: "none" },
      styles: { root: { fontWeight: 600, letterSpacing: 0 } },
      // Smallest badge text stays readable (11px instead of 9px).
      vars: (_theme, props) =>
        props.size === "xs"
          ? { root: { "--badge-fz": "11px", "--badge-height": "18px" } }
          : { root: {} },
    }),
    Table: { defaultProps: { verticalSpacing: "sm", highlightOnHover: true } },
    // Long dialogs scroll inside with a visible scrollbar instead of ending at
    // the window edge (macOS hides overlay scrollbars).
    // Dialogs scroll natively; the scrollbar is always visible (styles.css).
    Modal: {
      defaultProps: {
        radius: "md",
        overlayProps: { backgroundOpacity: 0.45 },
        yOffset: "3dvh",
        closeButtonProps: schliessen,
      },
    },
    Drawer: {
      defaultProps: {
        overlayProps: { backgroundOpacity: 0.35 },
        closeButtonProps: schliessen,
      },
    },
    ScrollArea: { defaultProps: { type: "auto", scrollbarSize: 10 } },
    // Spin buttons are not focusable and unnamed; arrow keys still work.
    NumberInput: { defaultProps: { hideControls: true } },
    Tooltip: { defaultProps: { withArrow: true, openDelay: 300 } },
  },
});
