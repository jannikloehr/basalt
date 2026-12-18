import i18n from "i18next";
import { Badge, createTheme, type MantineColorsTuple } from "@mantine/core";

// Grisma design tokens (2026-12 redesign): a quiet, documentary look –
// grisma greys, one petrol accent, status colours reserved for status.
// Petrol: links and primary actions. Kept away from green/yellow/red, which
// carry meaning in an ISMS.
const petrol: MantineColorsTuple = [
  "#eaf2f4",
  "#d2e2e7",
  "#a7c5ce",
  "#78a5b3",
  "#53899b",
  "#3d788b",
  "#2a6577",
  "#1f4e5f",
  "#173d4b",
  "#0f2c37",
];

// Cool grisma greys for borders, secondary text and sunken surfaces.
const stein: MantineColorsTuple = [
  "#f7f8f9",
  "#f0f2f3",
  "#e4e7ea",
  "#d9dde1",
  "#bec5cb",
  "#9aa3ab",
  "#5b6670",
  "#46515b",
  "#2e363e",
  "#1c2329",
];

// Grisma: cool blue-grey surfaces for dark mode. dark[0] text, dark[2]
// secondary text (6:1 on dark[8]), dark[4] borders, dark[7] surfaces,
// dark[8] page.
const grisma: MantineColorsTuple = [
  "#d9dfe4",
  "#b8c1c9",
  "#96a2ad",
  "#6f7c88",
  "#3c4650",
  "#313a43",
  "#262e36",
  "#1e252c",
  "#181e24",
  "#12171c",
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
  colors: { brand: petrol, gray: stein, dark: grisma },
  primaryShade: { light: 7, dark: 3 },
  black: "#1c2329",
  // The family follows the personal setting (lib/darstellung.ts).
  fontFamily: "var(--grisma-font)",
  // Only for BSI identifiers (SYS.1.1, GP-001): they are codes, not prose.
  fontFamilyMonospace: "'IBM Plex Mono', ui-monospace, monospace",
  headings: {
    // The family follows the personal setting (lib/darstellung.ts).
    fontFamily: "var(--grisma-font)",
    fontWeight: "600",
    sizes: {
      h1: { fontSize: "1.75rem", lineHeight: "1.2" },
      h2: { fontSize: "1.3125rem", lineHeight: "1.3" },
      h3: { fontSize: "1.125rem", lineHeight: "1.35" },
      h4: { fontSize: "1rem", lineHeight: "1.4" },
      h5: { fontSize: "0.9375rem", lineHeight: "1.4" },
    },
  },
  // Small radii: controls 4, surfaces 6. Hierarchy comes from spacing and
  // rules, not from rounded boxes.
  defaultRadius: "sm",
  radius: { xs: "2px", sm: "4px", md: "6px", lg: "8px", xl: "12px" },
  // Shadows only for things that float (menus, dialogs).
  shadows: {
    xs: "none",
    sm: "0 1px 2px rgba(28, 35, 41, 0.06)",
    md: "0 6px 20px rgba(28, 35, 41, 0.12)",
    lg: "0 12px 32px rgba(28, 35, 41, 0.16)",
    xl: "0 20px 48px rgba(28, 35, 41, 0.2)",
  },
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
    Button: {
      defaultProps: { radius: "sm" },
      styles: { root: { fontWeight: 500 } },
    },
    // Notes: a coloured rule on the left instead of a filled block.
    Alert: { defaultProps: { variant: "light", radius: "xs" } },
    Badge: Badge.extend({
      defaultProps: { radius: "xs", tt: "none" },
      styles: { root: { fontWeight: 500, letterSpacing: 0 } },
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
        shadow: "xl",
        overlayProps: { backgroundOpacity: 0.4 },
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
