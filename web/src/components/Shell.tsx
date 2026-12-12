import {
  ActionIcon,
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
  IconUsersGroup,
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
} from "@tabler/icons-react";
import { useQuery } from "@tanstack/react-query";
import { Link, Outlet, useRouterState } from "@tanstack/react-router";
import { useAuth } from "react-oidc-context";
import {
  aktiverMandant,
  canAudit,
  canDelete,
  canVerwalten,
  wechsleMandant,
} from "../api";
import { ROLLEN_NAMEN } from "./rollen";
import { MandantenPage } from "../pages/MandantenPage";
import { EinrichtungPage } from "../pages/EinrichtungPage";
import { PlattformPage } from "../pages/PlattformPage";
import { useApi, useMe } from "../lib/context";
import { BasaltMark } from "./BasaltMark";
import { FunktionsSuche } from "./FunktionsSuche";
import { DarstellungDialog } from "./DarstellungDialog";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { SPRACHEN } from "../i18n";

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
              onClick={() => void i18n.changeLanguage(l.code)}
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
  if (!me || (me.mandanten?.length ?? 0) < 2) return null;
  return (
    <Select
      size="xs"
      w={180}
      visibleFrom="sm"
      aria-label={t("Mandant wechseln")}
      placeholder={t("Mandant wählen")}
      leftSection={<IconBuilding size={14} />}
      data={me.mandanten.map((m) => m.id)}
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
      icon: IconListDetails,
      active: pathname.startsWith(`${base}/struktur`),
    },
    {
      to: "/verbuende/$id/graph",
      label: t("Abhängigkeiten"),
      icon: IconChartDots3,
      active: pathname.startsWith(`${base}/graph`),
    },
    {
      to: "/verbuende/$id/netzplan",
      label: t("Netzplan"),
      icon: IconTopologyStar3,
      active: pathname.startsWith(`${base}/netzplan`),
    },
    {
      to: "/verbuende/$id/schutzbedarf",
      label: t("Schutzbedarf"),
      icon: IconShieldHalfFilled,
      active: pathname.startsWith(`${base}/schutzbedarf`),
    },
    {
      to: "/verbuende/$id/check",
      label: t("Modellierung & Check"),
      icon: IconChecklist,
      active: pathname.startsWith(`${base}/check`),
    },
    {
      to: "/verbuende/$id/risiko",
      label: t("Risikoanalyse"),
      icon: IconAlertTriangle,
      active: pathname.startsWith(`${base}/risiko`),
      modul: "grundschutzScope",
    },
    {
      to: "/verbuende/$id/iso27001",
      label: "ISO 27001 (SoA)",
      icon: IconCertificate,
      active: pathname.startsWith(`${base}/iso27001`),
      modul: "iso27001",
    },
    {
      to: "/verbuende/$id/bcm",
      label: "BCM (200-4)",
      icon: IconHeartbeat,
      active: pathname.startsWith(`${base}/bcm`),
      modul: "bcm",
    },
    {
      to: "/verbuende/$id/tisax",
      label: "TISAX (ISA)",
      icon: IconCar,
      active: pathname.startsWith(`${base}/tisax`),
      modul: "tisax",
    },
    {
      to: "/verbuende/$id/methodik",
      label: t("Methodik-Check"),
      icon: IconListCheck,
      active: pathname.startsWith(`${base}/methodik`),
      modul: "grundschutzScope",
    },
    {
      to: "/verbuende/$id/audits",
      label: t("Audits"),
      icon: IconClipboardCheck,
      active: pathname.startsWith(`${base}/audits`),
    },
    {
      to: "/verbuende/$id/reports",
      label: t("Reports"),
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
      i as { modul?: "iso27001" | "tisax" | "bcm" | "grundschutzScope" }
    ).modul;
    if (!m || i.active) return true;
    if (!mod) return false;
    if (m === "grundschutzScope") return !mod.eingeschraenkt || mod.grundschutz;
    return mod[m];
  });
  return (
    <>
      <Divider my="sm" />
      <Text size="sm" fw={700} px="sm" mb={4} lineClamp={1}>
        {v?.name ?? t("Informationsverbund")}
      </Text>
      {sichtbar.map((i) => (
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
      ))}
    </>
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
                  <BasaltMark />
                </div>
                <div>
                  <Text fw={700} size="md" lh={1.1}>
                    Basalt
                  </Text>
                  <Text size="xs" c="dimmed" lh={1.1} visibleFrom="sm">
                    {t("Informationssicherheit nach IT-Grundschutz")}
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
          {/* Tenant pages only once a tenant is selected. */}
          {me?.tenantId && (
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
              {verbundId && <VerbundNav id={verbundId} pathname={pathname} />}
            </>
          )}
        </AppShell.Section>
        <AppShell.Section>
          <Divider mb="sm" />
          {canVerwalten(me) && (
            <NavLink
              component={Link}
              to="/import"
              label={t("Import")}
              leftSection={<IconFileImport size={18} stroke={1.6} />}
              active={pathname.startsWith("/import")}
              onClick={close}
            />
          )}
          {(me?.mandanten?.length ?? 0) > 1 && (
            <NavLink
              component={Link}
              to="/mandanten"
              label={t("Mandanten")}
              leftSection={<IconBuilding size={18} stroke={1.6} />}
              active={pathname.startsWith("/mandanten")}
              onClick={close}
            />
          )}
          {me?.betreiber && me.betrieb && (
            <NavLink
              component={Link}
              to="/plattform"
              label={t("Betrieb")}
              leftSection={<IconServerCog size={18} stroke={1.6} />}
              active={pathname.startsWith("/plattform")}
              onClick={close}
            />
          )}
          {canDelete(me) && (
            <NavLink
              component={Link}
              to="/gruppen"
              label={t("Gruppen")}
              leftSection={<IconUsersGroup size={18} stroke={1.6} />}
              active={pathname.startsWith("/gruppen")}
              onClick={close}
            />
          )}
          {me?.tenantId && (
            <NavLink
              component={Link}
              to="/einstellungen"
              label={t("Einstellungen")}
              leftSection={<IconAdjustments size={18} stroke={1.6} />}
              active={pathname.startsWith("/einstellungen")}
              onClick={close}
            />
          )}
        </AppShell.Section>
        {canAudit(me) && (
          <AppShell.Section>
            <NavLink
              component={Link}
              to="/audit"
              label={t("Änderungsprotokoll")}
              leftSection={<IconHistory size={18} stroke={1.6} />}
              active={pathname.startsWith("/audit")}
              onClick={close}
            />
          </AppShell.Section>
        )}
        <RechtlicheLinks />
      </AppShell.Navbar>

      <AppShell.Main
        className="app-main"
        id="inhalt"
        tabIndex={-1}
        style={{ outline: "none" }}
      >
        {/* Pages load tenant data: only once a tenant is known. */}
        {!me ? null : !me.betrieb ? (
          <EinrichtungPage />
        ) : me.tenantId ? (
          <Outlet />
        ) : pathname.startsWith("/plattform") ||
          (me.betreiber && (me.mandanten?.length ?? 0) === 0) ? (
          <PlattformPage />
        ) : (
          <MandantenPage />
        )}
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
