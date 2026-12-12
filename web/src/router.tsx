import { AuditDetailPage, AuditsPage } from "./pages/verbund/AuditsPage";
import { NichtGefunden } from "./components/Fehler";
import {
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { Shell } from "./components/Shell";
import { VerbundListPage } from "./pages/VerbundListPage";
import { CockpitPage } from "./pages/CockpitPage";
import { AufgabenPage } from "./pages/AufgabenPage";
import { AuditLogPage } from "./pages/AuditLogPage";
import { KatalogePage } from "./pages/katalog/KatalogePage";
import { KatalogBrowserPage } from "./pages/katalog/KatalogBrowserPage";
import { VerbundLayout } from "./pages/verbund/VerbundLayout";
import { VerbundOverview } from "./pages/verbund/VerbundOverview";
import { StrukturPage } from "./pages/verbund/StrukturPage";
import { GraphPage } from "./pages/verbund/GraphPage";
import { StammdatenPage } from "./pages/verbund/StammdatenPage";
import { SchutzbedarfPage } from "./pages/verbund/SchutzbedarfPage";
import { CheckPage } from "./pages/verbund/CheckPage";
import { RisikoPage } from "./pages/verbund/RisikoPage";
import { MethodikPage } from "./pages/verbund/MethodikPage";
import { NetzplanPage } from "./pages/verbund/NetzplanPage";
import { SoaPage } from "./pages/verbund/SoaPage";
import { BcmPage } from "./pages/verbund/BcmPage";
import { TisaxPage } from "./pages/verbund/TisaxPage";
import { ReportsPage } from "./pages/verbund/ReportsPage";
import { EinstellungenPage } from "./pages/EinstellungenPage";
import { ImportPage } from "./pages/ImportPage";
import { MandantenPage } from "./pages/MandantenPage";
import { PlattformPage } from "./pages/PlattformPage";
import { GruppenPage } from "./pages/GruppenPage";
import { GefaehrdungenPage } from "./pages/GefaehrdungenPage";
import { Nis2Page } from "./pages/Nis2Page";

const rootRoute = createRootRoute({
  component: Shell,
  notFoundComponent: NichtGefunden,
});

const cockpitRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/",
  component: CockpitPage,
});
const aufgabenRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/aufgaben",
  component: AufgabenPage,
});
const listRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/verbuende",
  component: VerbundListPage,
});
const katalogeRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/kataloge",
  component: KatalogePage,
});
const katalogRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/kataloge/$id",
  component: KatalogBrowserPage,
});
const auditRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/audit",
  component: AuditLogPage,
});

export const verbundRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/verbuende/$id",
  component: VerbundLayout,
});
const overviewRoute = createRoute({
  getParentRoute: () => verbundRoute,
  path: "/",
  component: VerbundOverview,
});
const strukturRoute = createRoute({
  getParentRoute: () => verbundRoute,
  path: "struktur",
  component: StrukturPage,
  validateSearch: (
    s: Record<string, unknown>,
  ): { kategorie?: string; objekt?: string } => ({
    kategorie: typeof s.kategorie === "string" ? s.kategorie : undefined,
    objekt: typeof s.objekt === "string" ? s.objekt : undefined,
  }),
});
const graphRoute = createRoute({
  getParentRoute: () => verbundRoute,
  path: "graph",
  component: GraphPage,
});
const schutzbedarfRoute = createRoute({
  getParentRoute: () => verbundRoute,
  path: "schutzbedarf",
  component: SchutzbedarfPage,
});
const checkRoute = createRoute({
  getParentRoute: () => verbundRoute,
  path: "check",
  component: CheckPage,
});
const netzplanRoute = createRoute({
  getParentRoute: () => verbundRoute,
  path: "netzplan",
  component: NetzplanPage,
});
const soaRoute = createRoute({
  getParentRoute: () => verbundRoute,
  path: "iso27001",
  component: SoaPage,
});
const bcmRoute = createRoute({
  getParentRoute: () => verbundRoute,
  path: "bcm",
  component: BcmPage,
});
const tisaxRoute = createRoute({
  getParentRoute: () => verbundRoute,
  path: "tisax",
  component: TisaxPage,
});
const auditsRoute = createRoute({
  getParentRoute: () => verbundRoute,
  path: "audits",
  component: AuditsPage,
});
const auditDetailRoute = createRoute({
  getParentRoute: () => verbundRoute,
  path: "audits/$auditId",
  component: AuditDetailPage,
});
const methodikRoute = createRoute({
  getParentRoute: () => verbundRoute,
  path: "methodik",
  component: MethodikPage,
});
const risikoRoute = createRoute({
  getParentRoute: () => verbundRoute,
  path: "risiko",
  component: RisikoPage,
});
const reportsRoute = createRoute({
  getParentRoute: () => verbundRoute,
  path: "reports",
  component: ReportsPage,
});
const einstellungenRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/einstellungen",
  component: EinstellungenPage,
});
const nis2Route = createRoute({
  getParentRoute: () => rootRoute,
  path: "/nis2",
  component: Nis2Page,
});
const gefaehrdungenRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/gefaehrdungen",
  component: GefaehrdungenPage,
});
const mandantenRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/mandanten",
  component: MandantenPage,
});
const plattformRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/plattform",
  component: PlattformPage,
});
const gruppenRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/gruppen",
  component: GruppenPage,
});
const importRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/import",
  component: ImportPage,
});
const stammdatenRoute = createRoute({
  getParentRoute: () => verbundRoute,
  path: "stammdaten",
  component: StammdatenPage,
});

export const router = createRouter({
  routeTree: rootRoute.addChildren([
    cockpitRoute,
    aufgabenRoute,
    listRoute,
    auditRoute,
    katalogeRoute,
    katalogRoute,
    einstellungenRoute,
    importRoute,
    mandantenRoute,
    gruppenRoute,
    plattformRoute,
    gefaehrdungenRoute,
    nis2Route,
    verbundRoute.addChildren([
      overviewRoute,
      strukturRoute,
      graphRoute,
      netzplanRoute,
      schutzbedarfRoute,
      checkRoute,
      risikoRoute,
      soaRoute,
      bcmRoute,
      tisaxRoute,
      methodikRoute,
      auditsRoute,
      auditDetailRoute,
      reportsRoute,
      stammdatenRoute,
    ]),
  ]),
  defaultPreload: "intent",
  defaultNotFoundComponent: NichtGefunden,
});

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
