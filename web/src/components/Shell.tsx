import {
  ActionIcon,
  Loader,
  Anchor,
  AppShell,
  Avatar,
  Badge,
  Burger,
  Divider,
  Group,
  Menu,
  NavLink,
  ScrollArea,
  Select,
  Stack,
  Text,
  Tooltip,
  UnstyledButton,
  useMantineColorScheme,
} from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import {
  IconBooks,
  IconBuilding,
  IconUserShield,
  IconUsersGroup,
  IconPlugConnected,
  IconGauge,
  IconBuildingFactory2,
  IconChartDots3,
  IconDeviceDesktop,
  IconHistory,
  IconLayoutDashboard,
  IconListDetails,
  IconLogout,
  IconLanguage,
  IconAccessible,
  IconMoon,
  IconSettings,
  IconChecklist,
  IconClipboardCheck,
  IconAlertTriangle,
  IconListCheck,
  IconTopologyStar3,
  IconCertificate,
  IconFlame,
  IconHeartbeat,
  IconScale,
  IconCar,
  IconFileAnalytics,
  IconAdjustments,
  IconFileImport,
  IconShieldHalfFilled,
  IconServerCog,
  IconSun,
  IconSelector,
  IconHelp,
  IconArrowLeft,
  IconTool,
  IconAlertOctagon,
} from "@tabler/icons-react";
import { useQuery } from "@tanstack/react-query";
import {
  Link,
  Outlet,
  useNavigate,
  useRouterState,
} from "@tanstack/react-router";
import { useAuth } from "react-oidc-context";
import {
  aktiverMandant,
  canAudit,
  canDelete,
  canVerwalten,
  wechsleMandant,
} from "../api";
import { ROLLEN_NAMEN } from "./rollen";
// Shown without a tenant (or before the initial setup): loaded on demand;
// a chunk replaced by a redeploy reloads the page once (lib/nachladen).
const MandantenPage = lazy(
  nachladen(() =>
    import("../pages/MandantenPage").then((m) => ({
      default: m.MandantenPage,
    })),
  ),
);
const EinrichtungPage = lazy(
  nachladen(() =>
    import("../pages/EinrichtungPage").then((m) => ({
      default: m.EinrichtungPage,
    })),
  ),
);
const PlattformPage = lazy(
  nachladen(() =>
    import("../pages/PlattformPage").then((m) => ({
      default: m.PlattformPage,
    })),
  ),
);
import { useApi, useMe } from "../lib/context";
import { GrismaMark } from "./GrismaMark";
import { FunktionsSuche } from "./FunktionsSuche";
import { DarstellungDialog } from "./DarstellungDialog";
import { lazy, Suspense, useState } from "react";
import { nachladen } from "../lib/nachladen";
import { useTranslation } from "react-i18next";
import { VorfallFristenHinweis } from "./VorfallFristenHinweis";
import { notifications } from "@mantine/notifications";
import { SPRACHEN, spracheWechseln } from "../i18n";

const ROLE_LABELS = ROLLEN_NAMEN;

function ColorSchemeToggle() {
  const { t } = useTranslation();
  const { colorScheme, setColorScheme } = useMantineColorScheme();
  const items = [
    { value: "light", label: t("Hell"), icon: IconSun },
    { value: "dark", label: t("Dunkel"), icon: IconMoon },
    { value: "auto", label: t("System"), icon: IconDeviceDesktop },
  ] as const;
  const Current =
    items.find((i) => i.value === colorScheme)?.icon ?? IconDeviceDesktop;
  return (
    <Menu position="bottom-end" width={160}>
      <Menu.Target>
        <Tooltip label={t("Darstellung")}>
          <ActionIcon
            variant="default"
            size="lg"
            aria-label={t("Darstellung wählen")}
          >
            <Current size={18} />
          </ActionIcon>
        </Tooltip>
      </Menu.Target>
      <Menu.Dropdown>
        {items.map((i) => (
          <Menu.Item
            key={i.value}
            leftSection={<i.icon size={16} />}
            onClick={() => setColorScheme(i.value)}
            fw={colorScheme === i.value ? 600 : undefined}
          >
            {t(i.label)}
          </Menu.Item>
        ))}
      </Menu.Dropdown>
    </Menu>
  );
}

function UserMenu() {
  const auth = useAuth();
  const { t, i18n } = useTranslation();
  const [darstellung, setDarstellung] = useState(false);
  const { data: me } = useMe();
  if (!me) return null;
  const display = me.name || me.username;
  const initials = display
    .split(/\s+/)
    .map((p) => p[0])
    .join("")
    .slice(0, 2)
    .toUpperCase();
  return (
    <>
      <DarstellungDialog
        opened={darstellung}
        onClose={() => setDarstellung(false)}
      />
      <Menu position="bottom-end" width={260}>
        <Menu.Target>
          <UnstyledButton aria-label={t("Benutzermenü")}>
            <Group gap="xs">
              <Avatar color="brand" radius="xl" size={34}>
                {initials}
              </Avatar>
              <Stack gap={0} visibleFrom="sm">
                <Text size="sm" fw={600} lh={1.2}>
                  {display}
                </Text>
                {me.betrieb === "dienstleister" && (
                  <Text size="xs" c="dimmed" lh={1.2}>
                    {me.tenantId}
                  </Text>
                )}
              </Stack>
            </Group>
          </UnstyledButton>
        </Menu.Target>
        <Menu.Dropdown>
          {me.betrieb === "dienstleister" && (
            <Menu.Label>{t("Mandant")}</Menu.Label>
          )}
          {me.betrieb !== "dienstleister"
            ? null
            : (me.mandanten?.length ?? 0) > 1
              ? me.mandanten.map((m) => (
                  <Menu.Item
                    key={m.id}
                    leftSection={<IconBuilding size={16} />}
                    fw={m.id === me.tenantId ? 700 : undefined}
                    aria-current={m.id === me.tenantId ? "true" : undefined}
                    onClick={() => m.id !== me.tenantId && wechsleMandant(m.id)}
                  >
                    {m.id}
                  </Menu.Item>
                ))
              : me.tenantId && <Menu.Item disabled>{me.tenantId}</Menu.Item>}
          <Menu.Label>{t("Rollen")}</Menu.Label>
          <Group gap={4} px="sm" pb="xs">
            {me.roles
              .filter((r) => ROLE_LABELS[r])
              .map((r) => (
                <Badge key={r} variant="light" size="sm">
                  {t(ROLE_LABELS[r])}
                </Badge>
              ))}
          </Group>
          <Menu.Item
            leftSection={<IconHelp size={16} />}
            component={Link}
            to="/hilfe"
          >
            {t("Hilfe (Benutzerhandbuch)")}
          </Menu.Item>
          <Menu.Item
            leftSection={<IconAccessible size={16} />}
            onClick={() => setDarstellung(true)}
          >
            {t("Darstellung & Barrierefreiheit")}
          </Menu.Item>
          <Menu.Label>Sprache / Language</Menu.Label>
          {SPRACHEN.map((l) => (
            <Menu.Item
              key={l.code}
              leftSection={<IconLanguage size={16} />}
              fw={i18n.language === l.code ? 700 : undefined}
              aria-current={i18n.language === l.code ? "true" : undefined}
              onClick={() =>
                spracheWechseln(l.code).catch(() =>
                  notifications.show({
                    color: "red",
                    message: t(
                      "Die Sprache konnte nicht geladen werden. Bitte die Seite neu laden.",
                    ),
                  }),
                )
              }
              lang={l.code}
            >
              {t(l.label)}
            </Menu.Item>
          ))}
          <Menu.Divider />
          <Menu.Item
            color="red"
            leftSection={<IconLogout size={16} />}
            onClick={() => auth.signoutRedirect()}
          >
            {t("Abmelden")}
          </Menu.Item>
        </Menu.Dropdown>
      </Menu>
    </>
  );
}

/** Tenant switcher for people in several tenants (consultants). */
function MandantWahl() {
  const { t } = useTranslation();
  const { data: me } = useMe();
  const api = useApi();
  const mehrere = (me?.mandanten?.length ?? 0) > 1;
  const { data: infos } = useQuery({
    queryKey: ["mandanten"],
    queryFn: api.mandanten,
    staleTime: 5 * 60_000,
    enabled: mehrere,
  });
  if (!me || !mehrere) return null;
  const name = (id: string) =>
    infos?.find((m) => m.id === id)?.organisation || id;
  return (
    <Select
      size="xs"
      w={220}
      searchable
      visibleFrom="sm"
      aria-label={t("Mandant wechseln")}
      placeholder={t("Mandant wählen")}
      leftSection={<IconBuilding size={14} />}
      data={me.mandanten.map((m) => ({ value: m.id, label: name(m.id) }))}
      value={me.tenantId || aktiverMandant()}
      allowDeselect={false}
      onChange={(v) => v && v !== me.tenantId && wechsleMandant(v)}
    />
  );
}

/** Navigation inside an Informationsverbund. */
function VerbundNav({ id, pathname }: { id: string; pathname: string }) {
  const { t } = useTranslation();
  const api = useApi();
  const { data: v } = useQuery({
    queryKey: ["verbuende", id],
    queryFn: () => api.getVerbund(id),
  });
  // Pages depend on the catalogs assigned to the Verbund.
  const { data: mod } = useQuery({
    queryKey: ["verbuende", id, "module"],
    queryFn: () => api.module(id),
  });
  const base = `/verbuende/${id}`;
  const items = [
    {
      to: "/verbuende/$id",
      label: t("Übersicht"),
      icon: IconLayoutDashboard,
      active: pathname === base,
    },
    {
      to: "/verbuende/$id/struktur",
      label: t("Strukturanalyse"),
      phase: "analyse",
      icon: IconListDetails,
      active: pathname.startsWith(`${base}/struktur`),
    },
    {
      to: "/verbuende/$id/graph",
      label: t("Abhängigkeiten"),
      phase: "analyse",
      icon: IconChartDots3,
      active: pathname.startsWith(`${base}/graph`),
    },
    {
      to: "/verbuende/$id/netzplan",
      label: t("Netzplan"),
      phase: "analyse",
      icon: IconTopologyStar3,
      active: pathname.startsWith(`${base}/netzplan`),
    },
    {
      to: "/verbuende/$id/schutzbedarf",
      label: t("Schutzbedarf"),
      phase: "analyse",
      icon: IconShieldHalfFilled,
      active: pathname.startsWith(`${base}/schutzbedarf`),
    },
    {
      to: "/verbuende/$id/check",
      label: t("Modellierung & Check"),
      phase: "anforderungen",
      icon: IconChecklist,
      active: pathname.startsWith(`${base}/check`),
    },
    {
      to: "/verbuende/$id/risiko",
      label: t("Risikoanalyse"),
      phase: "anforderungen",
      icon: IconAlertTriangle,
      active: pathname.startsWith(`${base}/risiko`),
      modul: "grundschutzScope",
    },
    {
      to: "/verbuende/$id/iso27001",
      label: "ISO 27001 (SoA)",
      phase: "anforderungen",
      icon: IconCertificate,
      active: pathname.startsWith(`${base}/iso27001`),
      modul: "iso27001",
    },
    {
      to: "/verbuende/$id/bcm",
      label: "BCM (200-4)",
      phase: "anforderungen",
      icon: IconHeartbeat,
      active: pathname.startsWith(`${base}/bcm`),
      modul: "bcm",
    },
    {
      to: "/verbuende/$id/tisax",
      label: "TISAX (ISA)",
      phase: "anforderungen",
      icon: IconCar,
      active: pathname.startsWith(`${base}/tisax`),
      modul: "tisax",
    },
    {
      to: "/verbuende/$id/methodik",
      label: t("Methodik-Check"),
      phase: "pruefen",
      icon: IconListCheck,
      active: pathname.startsWith(`${base}/methodik`),
      modul: "grundschutz",
    },
    {
      to: "/verbuende/$id/audits",
      label: t("Audits"),
      phase: "pruefen",
      icon: IconClipboardCheck,
      active: pathname.startsWith(`${base}/audits`),
    },
    {
      to: "/verbuende/$id/reports",
      label: t("Reports"),
      phase: "pruefen",
      icon: IconFileAnalytics,
      active: pathname.startsWith(`${base}/reports`),
    },
    {
      to: "/verbuende/$id/stammdaten",
      label: t("Stammdaten & Historie"),
      icon: IconSettings,
      active: pathname.startsWith(`${base}/stammdaten`),
    },
  ];
  // Access limited to frameworks (e.g. TISAX only) hides the other modules.
  const sichtbar = items.filter((i) => {
    const m = (
      i as {
        modul?:
          "iso27001" | "tisax" | "bcm" | "grundschutzScope" | "grundschutz";
      }
    ).modul;
    if (!m || i.active) return true;
    if (!mod) return false;
    // The Methodik-Check judges the BSI 200-2 approach: only with an
    // IT-Grundschutz catalog. The risk analysis is open to every Verbund
    // without restricted access (ISO 27001 needs one as well).
    if (m === "grundschutz") return mod.grundschutz || mod.typen.length === 0;
    if (m === "grundschutzScope") return !mod.eingeschraenkt || mod.grundschutz;
    return mod[m];
  });
  const phasen: [string | undefined, string][] = [
    [undefined, ""],
    ["analyse", t("Analyse")],
    ["anforderungen", t("Anforderungen")],
    ["pruefen", t("Prüfen & Berichten")],
  ];
  const link = (i: (typeof sichtbar)[number]) => (
    <NavLink
      key={i.to}
      component={Link}
      to={i.to}
      params={{ id } as never}
      activeOptions={{ exact: true }}
      label={t(i.label)}
      leftSection={<i.icon size={18} stroke={1.6} />}
      active={i.active}
    />
  );
  const phaseVon = (i: (typeof sichtbar)[number]) =>
    (i as { phase?: string }).phase;
  const stammdaten = sichtbar.filter((i) => i.to.endsWith("stammdaten"));
  return (
    <>
      <Divider my="xs" />
      <VerbundWechsler id={id} name={v?.name} />
      {phasen.map(([key, titel]) => {
        const teil = sichtbar.filter(
          (i) => phaseVon(i) === key && !stammdaten.includes(i),
        );
        if (teil.length === 0) return null;
        return (
          <div
            key={key ?? "start"}
            role="group"
            aria-label={titel || undefined}
          >
            {titel && <NavGruppe titel={titel} />}
            {teil.map(link)}
          </div>
        );
      })}
      {stammdaten.map(link)}
    </>
  );
}

/** Administration: collapsed unless one of its pages is open. */
function VerwaltungNav({
  pathname,
  onNavigate,
}: {
  pathname: string;
  onNavigate: () => void;
}) {
  const { t } = useTranslation();
  const { data: me } = useMe();
  const eintraege = [
    canVerwalten(me) && {
      to: "/import",
      label: t("Import"),
      icon: IconFileImport,
    },
    canAudit(me) && {
      to: "/personen",
      label: t("Personen & Rechte"),
      icon: IconUserShield,
    },
    canDelete(me) && {
      to: "/gruppen",
      label: t("Gruppen"),
      icon: IconUsersGroup,
    },
    canDelete(me) && {
      to: "/schnittstellen",
      label: t("Schnittstellen"),
      icon: IconPlugConnected,
    },
    me?.tenantId && {
      to: "/einstellungen",
      label: t("Einstellungen"),
      icon: IconAdjustments,
    },
    canAudit(me) && {
      to: "/audit",
      label: t("Änderungsprotokoll"),
      icon: IconHistory,
    },
    me?.betreiber &&
      me.betrieb && {
        to: "/plattform",
        label: t("Betrieb"),
        icon: IconServerCog,
      },
  ].filter(Boolean) as { to: string; label: string; icon: typeof IconTool }[];
  const aktiv = eintraege.some((e) => pathname.startsWith(e.to));
  const [offen, setOffen] = useState(aktiv);
  if (eintraege.length === 0) return null;
  return (
    <NavLink
      label={t("Verwaltung")}
      leftSection={<IconTool size={18} stroke={1.6} />}
      opened={offen || aktiv}
      onChange={setOffen}
      childrenOffset={12}
    >
      {eintraege.map((e) => (
        <NavLink
          key={e.to}
          component={Link}
          to={e.to}
          label={e.label}
          leftSection={<e.icon size={18} stroke={1.6} />}
          active={pathname.startsWith(e.to)}
          onClick={onNavigate}
        />
      ))}
    </NavLink>
  );
}

/** Name of the active tenant in the header (organisation from branding). */
function MandantName() {
  const { t } = useTranslation();
  const api = useApi();
  const { data: me } = useMe();
  const { data: ms } = useQuery({
    queryKey: ["mandanten"],
    queryFn: api.mandanten,
    staleTime: 5 * 60_000,
    enabled: !!me?.tenantId,
  });
  const m = ms?.find((x) => x.aktiv);
  return (
    <>
      {m?.organisation ||
        me?.tenantId ||
        t("Informationssicherheitsmanagement")}
    </>
  );
}

/** Small heading that groups navigation entries. */
function NavGruppe({ titel }: { titel: string }) {
  return (
    <Text size="sm" fw={600} c="dimmed" px="sm" mt="md" mb={4} aria-hidden>
      {titel}
    </Text>
  );
}

/** Name of the open Verbund; opens a menu to switch to another one. */
function VerbundWechsler({ id, name }: { id: string; name?: string }) {
  const { t } = useTranslation();
  const api = useApi();
  const navigate = useNavigate();
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const { data: vs } = useQuery({
    queryKey: ["verbuende"],
    queryFn: api.listVerbuende,
    staleTime: 60_000,
  });
  const andere = (vs ?? []).filter((v) => v.id !== id);
  const titel = name ?? t("Informationsverbund");
  if (andere.length === 0)
    return (
      <Text size="sm" fw={700} px="sm" mb={4} lineClamp={2}>
        {titel}
      </Text>
    );
  // Stay on the same step when switching (e.g. Schutzbedarf → Schutzbedarf).
  const schritt = pathname
    .replace(/^\/verbuende\/[0-9a-f-]{36}/, "")
    .split("/")
    .slice(0, 2)
    .join("/");
  return (
    <Menu position="bottom-start" width={240} withinPortal>
      <Menu.Target>
        <UnstyledButton
          px="sm"
          py={4}
          mb={4}
          w="100%"
          aria-label={t("Informationsverbund wechseln (aktuell: {{v}})", {
            v: titel,
          })}
        >
          <Group gap={4} wrap="nowrap" justify="space-between">
            <Text size="sm" fw={700} lineClamp={2}>
              {titel}
            </Text>
            <IconSelector size={16} aria-hidden style={{ flexShrink: 0 }} />
          </Group>
        </UnstyledButton>
      </Menu.Target>
      <Menu.Dropdown>
        <Menu.Label>{t("Informationsverbund wechseln")}</Menu.Label>
        {andere.slice(0, 15).map((v) => (
          <Menu.Item
            key={v.id}
            onClick={() =>
              void navigate({ to: `/verbuende/${v.id}${schritt}` })
            }
          >
            {v.name}
          </Menu.Item>
        ))}
        <Menu.Divider />
        <Menu.Item onClick={() => void navigate({ to: "/verbuende" })}>
          {t("Alle Verbünde")}
        </Menu.Item>
      </Menu.Dropdown>
    </Menu>
  );
}

export function Shell() {
  const { t } = useTranslation();
  const [opened, { toggle, close }] = useDisclosure();
  const { data: me } = useMe();
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const verbundId = pathname.match(/^\/verbuende\/([0-9a-f-]{36})/)?.[1];

  return (
    <AppShell
      header={{ height: 60 }}
      navbar={{ width: 260, breakpoint: "sm", collapsed: { mobile: !opened } }}
      padding="lg"
    >
      <a className="skip-link" href="#inhalt">
        {t("Zum Inhalt springen")}
      </a>
      <AppShell.Header>
        <Group h="100%" px="md" justify="space-between">
          <Group gap="sm">
            <Burger
              opened={opened}
              onClick={toggle}
              hiddenFrom="sm"
              size="sm"
              aria-label={t("Navigation")}
            />
            <Link to="/" style={{ textDecoration: "none", color: "inherit" }}>
              <Group gap={10}>
                <div className="app-brand">
                  <GrismaMark />
                </div>
                <div>
                  <Text fw={700} size="md" lh={1.1}>
                    Grisma
                  </Text>
                  <Text size="xs" c="dimmed" lh={1.1} visibleFrom="sm">
                    <MandantName />
                  </Text>
                </div>
              </Group>
            </Link>
          </Group>
          <Group gap="sm">
            <MandantWahl />
            <ColorSchemeToggle />
            <UserMenu />
          </Group>
        </Group>
      </AppShell.Header>

      <AppShell.Navbar p="sm" aria-label={t("Hauptnavigation")}>
        <AppShell.Section>
          <FunktionsSuche />
        </AppShell.Section>
        <AppShell.Section grow component={ScrollArea} onClick={close}>
          {(me?.mandanten?.length ?? 0) > 1 && !verbundId && (
            <NavLink
              component={Link}
              to="/mandanten"
              label={t("Mandanten-Portfolio")}
              leftSection={<IconBuilding size={18} stroke={1.6} />}
              active={pathname.startsWith("/mandanten")}
            />
          )}
          {/* Inside a Verbund the navigation shows only its steps. */}
          {me?.tenantId && verbundId && (
            <>
              <NavLink
                component={Link}
                to="/verbuende"
                label={t("Alle Verbünde")}
                leftSection={<IconArrowLeft size={18} stroke={1.6} />}
                active={false}
                activeOptions={{ exact: true }}
              />
              <VerbundNav id={verbundId} pathname={pathname} />
            </>
          )}
          {/* Tenant pages only once a tenant is selected. */}
          {me?.tenantId && !verbundId && (
            <>
              <NavLink
                component={Link}
                to="/"
                label={t("Cockpit")}
                leftSection={<IconGauge size={18} stroke={1.6} />}
                active={pathname === "/"}
              />
              <MeineAufgabenLink pathname={pathname} />
              <NavLink
                component={Link}
                to="/verbuende"
                label={t("Informationsverbünde")}
                leftSection={<IconBuildingFactory2 size={18} stroke={1.6} />}
                active={pathname === "/verbuende"}
              />
              <NavLink
                component={Link}
                to="/vorfaelle"
                label={t("Sicherheitsvorfälle")}
                leftSection={<IconAlertOctagon size={18} stroke={1.6} />}
                active={pathname.startsWith("/vorfaelle")}
              />
              <div role="group" aria-label={t("Bibliothek")}>
                <NavGruppe titel={t("Bibliothek")} />
                <NavLink
                  component={Link}
                  to="/kataloge"
                  label={t("Kataloge")}
                  leftSection={<IconBooks size={18} stroke={1.6} />}
                  active={pathname.startsWith("/kataloge")}
                />
                <NavLink
                  component={Link}
                  to="/gefaehrdungen"
                  label={t("Gefährdungen")}
                  leftSection={<IconFlame size={18} stroke={1.6} />}
                  active={pathname.startsWith("/gefaehrdungen")}
                />
                <NavLink
                  component={Link}
                  to="/nis2"
                  label={t("NIS2-Betroffenheit")}
                  leftSection={<IconScale size={18} stroke={1.6} />}
                  active={pathname.startsWith("/nis2")}
                />
              </div>
            </>
          )}
        </AppShell.Section>
        <AppShell.Section>
          <Divider mb="sm" />
          <VerwaltungNav pathname={pathname} onNavigate={close} />
          <NavLink
            component={Link}
            to="/hilfe"
            label={t("Hilfe")}
            leftSection={<IconHelp size={18} stroke={1.6} />}
            active={pathname.startsWith("/hilfe")}
            onClick={close}
          />
        </AppShell.Section>
        <RechtlicheLinks />
      </AppShell.Navbar>

      <AppShell.Main
        className="app-main"
        id="inhalt"
        tabIndex={-1}
        style={{ outline: "none" }}
      >
        <VorfallFristenHinweis />
        {/* Pages load tenant data: only once a tenant is known. */}
        <Suspense fallback={<Loader m="xl" />}>
          {!me ? null : !me.betrieb ? (
            <EinrichtungPage />
          ) : me.tenantId || pathname.startsWith("/hilfe") ? (
            <Outlet />
          ) : pathname.startsWith("/plattform") ||
            (me.betreiber && (me.mandanten?.length ?? 0) === 0) ? (
            <PlattformPage />
          ) : (
            <MandantenPage />
          )}
        </Suspense>
      </AppShell.Main>
    </AppShell>
  );
}

/** "Meine Aufgaben" with the number of open assigned requirements. */
function MeineAufgabenLink({ pathname }: { pathname: string }) {
  const { t } = useTranslation();
  const api = useApi();
  const { data: me } = useMe();
  const aktiv = !!me?.tenantId; // nothing to load before a tenant is chosen
  const q = useQuery({
    queryKey: ["aufgaben"],
    queryFn: api.aufgaben,
    staleTime: 60_000,
    enabled: aktiv,
  });
  const rf = useQuery({
    queryKey: ["rueckfragen"],
    queryFn: api.rueckfragen,
    staleTime: 60_000,
    enabled: aktiv,
  });
  // Open tasks plus open questions mentioning me.
  const n = (q.data?.length ?? 0) + (rf.data?.length ?? 0);
  return (
    <NavLink
      component={Link}
      to="/aufgaben"
      label={t("Meine Aufgaben")}
      leftSection={<IconChecklist size={18} stroke={1.6} />}
      rightSection={
        n > 0 ? (
          <Badge
            size="sm"
            variant="filled"
            circle={n < 10}
            aria-label={t("{{count}} offen", { count: n })}
          >
            {n}
          </Badge>
        ) : undefined
      }
      active={pathname.startsWith("/aufgaben")}
    />
  );
}

function RechtlicheLinks() {
  const { t } = useTranslation();
  const { privacyUrl, imprintUrl } = window.__GRC_CONFIG__;
  if (!privacyUrl && !imprintUrl) return null;
  return (
    <Group gap="md" px="sm" pt="xs">
      {privacyUrl && (
        <Anchor
          href={privacyUrl}
          target="_blank"
          rel="noopener noreferrer"
          size="xs"
          c="dimmed"
        >
          {t("Datenschutz")}
        </Anchor>
      )}
      {imprintUrl && (
        <Anchor
          href={imprintUrl}
          target="_blank"
          rel="noopener noreferrer"
          size="xs"
          c="dimmed"
        >
          {t("Impressum")}
        </Anchor>
      )}
    </Group>
  );
}
