import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  Card,
  Grid,
  NavLink,
  Stack,
  Text,
  TextInput,
  Title,
  Typography,
} from "@mantine/core";
import { IconSearch } from "@tabler/icons-react";
import { Link, useNavigate, useParams } from "@tanstack/react-router";
import { marked } from "marked";

// The user handbook (docs/handbuch/*.md) ships with the app: same source as
// the repository documentation, so docs and app cannot drift apart. Built
// in at build time; no request to the server.
const dateien = import.meta.glob<string>("@handbuch/*.md", {
  query: "?raw",
  import: "default",
  eager: true,
});

interface Kapitel {
  slug: string; // "05-modellierung-check"
  titel: string; // "5 Modellierung und Check"
  text: string;
}

const KAPITEL: Kapitel[] = Object.entries(dateien)
  .map(([pfad, text]) => {
    const slug = pfad.split("/").pop()!.replace(/\.md$/, "");
    const titel = /^#\s+(.+)$/m.exec(text)?.[1] ?? slug;
    return { slug, titel, text };
  })
  .sort((a, b) => a.slug.localeCompare(b.slug, "de", { numeric: true }));

const esc = (s: string) =>
  s
    .replace(/&/g, "&amp;")
    .replace(/"/g, "&quot;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;");

// The handbook is trusted repository content, built in at build time.
// Defence in depth on top of the CSP: raw HTML is escaped, link and image
// targets are restricted (no javascript:) and attributes are escaped.
const renderer = new marked.Renderer();
renderer.html = ({ text }) => esc(text);
// Images: only relative or https sources, alt and title escaped.
renderer.image = ({ href, title, text }) =>
  /^(https:\/\/|\.?\/?[\w./-]+$)/.test(href ?? "") &&
  !/^\s*javascript:/i.test(href ?? "")
    ? `<img src="${esc(href ?? "")}" alt="${esc(text ?? "")}"${title ? ` title="${esc(title)}"` : ""} loading="lazy">`
    : esc(text ?? "");
// Headings get ids, so "#anker" links within the handbook work.
renderer.heading = function ({ tokens, depth }) {
  const inhalt = this.parser.parseInline(tokens);
  const id = inhalt
    .replace(/<[^>]+>/g, "")
    .toLowerCase()
    .replace(/&[a-z]+;/g, "")
    .replace(/[^a-z0-9äöüß]+/g, "-")
    .replace(/^-+|-+$/g, "");
  return `<h${depth} id="${esc(id)}">${inhalt}</h${depth}>`;
};
renderer.link = function ({ href, tokens }) {
  const text = this.parser.parseInline(tokens);
  // Links between chapters ("05-modellierung-check.md#x") stay in the app.
  const m = /^(?:\.\/)?(\d\d-[a-z0-9-]+)\.md(#[\w-]*)?$/.exec(href ?? "");
  if (m) return `<a href="/hilfe/${m[1]}${m[2] ?? ""}">${text}</a>`;
  if (/^https:\/\//.test(href ?? ""))
    return `<a href="${esc(href)}" target="_blank" rel="noopener noreferrer">${text}</a>`;
  return text; // repository-relative links (e.g. ../import/…) have no target here
};

function html(k: Kapitel): string {
  return marked.parse(k.text, { renderer, async: false, gfm: true }) as string;
}

export function HilfePage() {
  const { t } = useTranslation();
  const params = useParams({ strict: false }) as { kapitel?: string };
  const [suche, setSuche] = useState("");
  const navigate = useNavigate();
  // Links between chapters stay in the single-page app (no full reload).
  const klick = (e: React.MouseEvent<HTMLDivElement>) => {
    const a = (e.target as HTMLElement).closest("a");
    const href = a?.getAttribute("href") ?? "";
    if (!a || !href.startsWith("/hilfe/") || e.metaKey || e.ctrlKey) return;
    e.preventDefault();
    const [pfad, anker] = href.split("#");
    void navigate({ to: pfad }).then(() => {
      if (anker) document.getElementById(anker)?.scrollIntoView();
    });
  };
  const aktuell = KAPITEL.find((k) => k.slug === params.kapitel) ?? KAPITEL[0];
  const s = suche.trim().toLowerCase();
  const treffer = s
    ? KAPITEL.filter((k) => k.text.toLowerCase().includes(s))
    : KAPITEL;
  const inhalt = useMemo(() => (aktuell ? html(aktuell) : ""), [aktuell]);

  if (!aktuell)
    return (
      <Text c="dimmed">
        {t("Das Handbuch ist in diesem Build nicht enthalten.")}
      </Text>
    );
  return (
    <Stack>
      <div>
        <Title order={1}>{t("Hilfe")}</Title>
        <Text c="dimmed" size="sm">
          {t(
            "Benutzerhandbuch von Basalt – von der Ersteinrichtung bis zu Audits. Die Inhalte gelten für diese Version.",
          )}
        </Text>
      </div>
      <Grid gap="lg">
        <Grid.Col span={{ base: 12, md: 4, lg: 3 }}>
          <Card p="xs" component="nav" aria-label={t("Kapitel")}>
            <TextInput
              size="xs"
              mb="xs"
              placeholder={t("Im Handbuch suchen")}
              aria-label={t("Im Handbuch suchen")}
              leftSection={<IconSearch size={14} aria-hidden />}
              value={suche}
              onChange={(e) => setSuche(e.currentTarget.value)}
            />
            {treffer.map((k) => (
              <NavLink
                key={k.slug}
                component={Link}
                to="/hilfe/$kapitel"
                params={{ kapitel: k.slug } as never}
                label={k.titel}
                active={k.slug === aktuell.slug}
              />
            ))}
            {treffer.length === 0 && (
              <Text size="sm" c="dimmed" p="xs">
                {t("Kein Kapitel enthält diesen Begriff.")}
              </Text>
            )}
          </Card>
        </Grid.Col>
        <Grid.Col span={{ base: 12, md: 8, lg: 9 }}>
          <Card component="article" aria-label={aktuell.titel}>
            <Typography className="handbuch">
              <div
                onClick={klick}
                dangerouslySetInnerHTML={{ __html: inhalt }}
              />
            </Typography>
          </Card>
        </Grid.Col>
      </Grid>
    </Stack>
  );
}
