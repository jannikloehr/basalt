import { NichtGefunden } from "./components/Fehler";
import {
  createRootRoute,
  createRoute,
  createRouter,
  lazyRouteComponent,
} from "@tanstack/react-router";
import { Shell } from "./components/Shell";

// Pages load on first use (one chunk each): the start needs only the shell.
const HilfePage = lazyRouteComponent(
  () => import("./pages/HilfePage"),
  "HilfePage",
);
const AuditDetailPage = lazyRouteComponent(
  () => import("./pages/verbund/AuditsPage"),
  "AuditDetailPage",
);
const AuditsPage = lazyRouteComponent(
  () => import("./pages/verbund/AuditsPage"),
  "AuditsPage",
);
const VerbundListPage = lazyRouteComponent(
  () => import("./pages/VerbundListPage"),
  "VerbundListPage",
);
const CockpitPage = lazyRouteComponent(
  () => import("./pages/CockpitPage"),
  "CockpitPage",
);
const AufgabenPage = lazyRouteComponent(
  () => import("./pages/AufgabenPage"),
  "AufgabenPage",
);
const AuditLogPage = lazyRouteComponent(
  () => import("./pages/AuditLogPage"),
  "AuditLogPage",
);
const KatalogePage = lazyRouteComponent(
  () => import("./pages/katalog/KatalogePage"),
  "KatalogePage",
);
const KatalogBrowserPage = lazyRouteComponent(
  () => import("./pages/katalog/KatalogBrowserPage"),
  "KatalogBrowserPage",
);
const VerbundLayout = lazyRouteComponent(
  () => import("./pages/verbund/VerbundLayout"),
  "VerbundLayout",
);
const VerbundOverview = lazyRouteComponent(
  () => import("./pages/verbund/VerbundOverview"),
  "VerbundOverview",
);
const StrukturPage = lazyRouteComponent(
  () => import("./pages/verbund/StrukturPage"),
  "StrukturPage",
);
const GraphPage = lazyRouteComponent(
  () => import("./pages/verbund/GraphPage"),
  "GraphPage",
);
const StammdatenPage = lazyRouteComponent(
  () => import("./pages/verbund/StammdatenPage"),
  "StammdatenPage",
);
const SchutzbedarfPage = lazyRouteComponent(
  () => import("./pages/verbund/SchutzbedarfPage"),
  "SchutzbedarfPage",
);
const CheckPage = lazyRouteComponent(
  () => import("./pages/verbund/CheckPage"),
  "CheckPage",
);
const RisikoPage = lazyRouteComponent(
  () => import("./pages/verbund/RisikoPage"),
  "RisikoPage",
);
const MethodikPage = lazyRouteComponent(
  () => import("./pages/verbund/MethodikPage"),
  "MethodikPage",
);
const NetzplanPage = lazyRouteComponent(
  () => import("./pages/verbund/NetzplanPage"),
  "NetzplanPage",
);
const SoaPage = lazyRouteComponent(
  () => import("./pages/verbund/SoaPage"),
  "SoaPage",
);
const BcmPage = lazyRouteComponent(
  () => import("./pages/verbund/BcmPage"),
  "BcmPage",
);
const TisaxPage = lazyRouteComponent(
  () => import("./pages/verbund/TisaxPage"),
  "TisaxPage",
);
const ReportsPage = lazyRouteComponent(
  () => import("./pages/verbund/ReportsPage"),
  "ReportsPage",
);
const EinstellungenPage = lazyRouteComponent(
  () => import("./pages/EinstellungenPage"),
  "EinstellungenPage",
);
const ImportPage = lazyRouteComponent(
  () => import("./pages/ImportPage"),
  "ImportPage",
);
const MandantenPage = lazyRouteComponent(
  () => import("./pages/MandantenPage"),
  "MandantenPage",
);
const PlattformPage = lazyRouteComponent(
  () => import("./pages/PlattformPage"),
  "PlattformPage",
);
const PersonenPage = lazyRouteComponent(
  () => import("./pages/PersonenPage"),
  "PersonenPage",
);
const SchnittstellenPage = lazyRouteComponent(
  () => import("./pages/SchnittstellenPage"),
  "SchnittstellenPage",
);
const GruppenPage = lazyRouteComponent(
  () => import("./pages/GruppenPage"),
  "GruppenPage",
);
const GefaehrdungenPage = lazyRouteComponent(
  () => import("./pages/GefaehrdungenPage"),
  "GefaehrdungenPage",
);
const Nis2Page = lazyRouteComponent(
  () => import("./pages/Nis2Page"),
  "Nis2Page",
);
const VorfaellePage = lazyRouteComponent(
  () => import("./pages/VorfaellePage"),
  "VorfaellePage",
);
const VorfallPage = lazyRouteComponent(
  () => import("./pages/VorfaellePage"),
  "VorfallPage",
);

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
  // punkt: open this checkpoint (e.g. from "Meine Aufgaben").
  validateSearch: (s: Record<string, unknown>): { punkt?: string } => ({
    punkt: typeof s.punkt === "string" ? s.punkt : undefined,
  }),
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
  // Deep link from "Rückfragen an mich": ?risiko=<risk id> opens it.
  validateSearch: (s: Record<string, unknown>): { risiko?: string } => ({
    risiko: typeof s.risiko === "string" ? s.risiko : undefined,
  }),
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
const vorfaelleRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/vorfaelle",
  component: VorfaellePage,
});
const vorfallRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/vorfaelle/$id",
  component: VorfallPage,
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
const hilfeRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/hilfe",
  component: HilfePage,
});
const hilfeKapitelRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/hilfe/$kapitel",
  component: HilfePage,
});
const plattformRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/plattform",
  component: PlattformPage,
});
const personenRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/personen",
  component: PersonenPage,
});
const schnittstellenRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/schnittstellen",
  component: SchnittstellenPage,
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
    schnittstellenRoute,
    personenRoute,
    plattformRoute,
    hilfeRoute,
    hilfeKapitelRoute,
    gefaehrdungenRoute,
    nis2Route,
    vorfaelleRoute,
    vorfallRoute,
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
