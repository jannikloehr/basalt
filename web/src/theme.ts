import { createTheme, type MantineColorsTuple } from "@mantine/core";

// Brand: a calm blue-violet that reads well in light and dark mode.
const brand: MantineColorsTuple = [
  "#eef1ff",
  "#dce0fb",
  "#b5bef1",
  "#8c99e8",
  "#6a7ae0",
  "#5466dc",
  "#485cdb",
  "#394dc3",
  "#3044af",
  "#243a9b",
];

export const theme = createTheme({
  primaryColor: "brand",
  colors: { brand },
  primaryShade: { light: 6, dark: 5 },
  fontFamily: "'Inter Variable', Inter, system-ui, -apple-system, 'Segoe UI', sans-serif",
  headings: {
    fontFamily: "'Inter Variable', Inter, system-ui, sans-serif",
    fontWeight: "650",
  },
  defaultRadius: "md",
  cursorType: "pointer",
  components: {
    Card: { defaultProps: { withBorder: true, radius: "lg", padding: "lg" } },
    Paper: { defaultProps: { radius: "lg" } },
    Button: { defaultProps: { radius: "md" } },
    Badge: { defaultProps: { radius: "sm" } },
    Table: { defaultProps: { verticalSpacing: "sm", highlightOnHover: true } },
    Modal: { defaultProps: { radius: "lg", overlayProps: { blur: 3, backgroundOpacity: 0.4 } } },
    Drawer: { defaultProps: { overlayProps: { blur: 2, backgroundOpacity: 0.3 } } },
    Tooltip: { defaultProps: { withArrow: true, openDelay: 300 } },
  },
});
