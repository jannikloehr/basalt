// Load test for Basalt (k6): many people working in one large
// Informationsverbund at the same time. Nightly in CI
// (.github/workflows/last.yml); locally see docs/performance.md.
//
// Authentication with API tokens from seed.sql (one per virtual user).
// Environment: BASE (default http://localhost:8080), VUS, DAUER, OBJEKTE.
import http from "k6/http";
import { check, fail, sleep } from "k6";
import exec from "k6/execution";

const BASE = __ENV.BASE || "http://localhost:8080";
const VUS = Number(__ENV.VUS || 20);
const OBJEKTE = Number(__ENV.OBJEKTE || 500);

export const options = {
  setupTimeout: "5m",
  scenarios: {
    arbeit: {
      executor: "constant-vus",
      vus: VUS,
      duration: __ENV.DAUER || "1m",
    },
  },
  thresholds: {
    http_req_failed: ["rate<0.01"],
    "http_req_duration{name:liste}": ["p(95)<500"],
    "http_req_duration{name:modellierung}": ["p(95)<1500"],
    "http_req_duration{name:risikoanalyse}": ["p(95)<2000"],
    "http_req_duration{name:cockpit}": ["p(95)<2000"],
    "http_req_duration{name:schreiben}": ["p(95)<500"],
    checks: ["rate>0.99"],
  },
};

// Same scheme as seed.sql; setup uses the tokens after the VUs' ones.
const token = (i) => "bas_k6" + String(i).padStart(41, "0");
const kopf = (i) => ({
  headers: {
    Authorization: `Bearer ${token(i)}`,
    "Content-Type": "application/json",
  },
});

function pruefe(res, status, was) {
  if (res.status !== status) {
    fail(`${was}: ${res.status} ${String(res.body).slice(0, 200)}`);
  }
  return res.status === 204 ? null : res.json();
}

export function setup() {
  // 300 requests per minute and token: setup spreads over 20 tokens
  // (seed.sql creates VUS + 20).
  const setupToken = (n) => VUS + 1 + (n % 20);
  const k = pruefe(http.get(`${BASE}/api/v1/kataloge`, kopf(setupToken(0))), 200, "kataloge");
  const gspp = k.kataloge.find((x) => x.kuerzel === "GSPP");
  if (!gspp) fail("Katalog GSPP fehlt");
  const v = pruefe(
    http.post(
      `${BASE}/api/v1/verbuende`,
      JSON.stringify({ name: "Lasttest", katalogIds: [gspp.id] }),
      kopf(setupToken(1)),
    ),
    201,
    "verbund",
  );
  const typen = ["it_system", "it_system", "anwendung", "raum", "netz", "geschaeftsprozess"];
  const ids = [];
  for (let i = 0; i < OBJEKTE; i++) {
    const o = pruefe(
      http.post(
        `${BASE}/api/v1/verbuende/${v.id}/zielobjekte`,
        JSON.stringify({ typ: typen[i % typen.length], name: `Objekt ${i}` }),
        kopf(setupToken(i)),
      ),
      201,
      "zielobjekt",
    );
    ids.push(o.id);
    // Every tenth object with high protection needs: risk analysis.
    if (i % 10 === 0) {
      pruefe(
        http.put(
          `${BASE}/api/v1/zielobjekte/${o.id}/schutzbedarf`,
          JSON.stringify({
            grundwert: "vertraulichkeit",
            methode: "manuell",
            wert: 3,
            begruendung: "Lasttest",
          }),
          kopf(setupToken(i + 1)),
        ),
        200,
        "schutzbedarf",
      );
    }
  }
  return { vid: v.id, ids };
}

export default function (d) {
  const h = kopf(exec.vu.idInTest);
  const ziel = d.ids[Math.floor(Math.random() * d.ids.length)];
  const api = `${BASE}/api/v1/verbuende/${d.vid}`;
  const ok = (res, name) =>
    check(res, { [`${name} 200`]: (r) => r.status === 200 });

  ok(http.get(`${api}/zielobjekte`, { ...h, tags: { name: "liste" } }), "zielobjekte");
  const m = http.get(`${api}/modellierung?ziel=${ziel}`, { ...h, tags: { name: "modellierung" } });
  ok(m, "modellierung");
  ok(http.get(`${api}/risikoanalyse?ziel=${ziel}`, { ...h, tags: { name: "risikoanalyse" } }), "risikoanalyse");
  if (exec.scenario.iterationInTest % 5 === 0) {
    ok(http.get(`${BASE}/api/v1/cockpit`, { ...h, tags: { name: "cockpit" } }), "cockpit");
  }

  // Document one requirement of the object (Grundschutz-Check).
  if (m.status === 200) {
    const daten = m.json();
    const z = daten.ziele.find((x) => x.zielobjektId === ziel);
    const e = z && z.eintraege.length ? z.eintraege[Math.floor(Math.random() * z.eintraege.length)] : null;
    if (e) {
      const u = daten.umsetzung[`${ziel}:${e.anforderungId}`];
      const res = http.put(
        `${api}/umsetzung`,
        JSON.stringify({
          zielobjektId: ziel,
          anforderungId: e.anforderungId,
          status: ["ja", "teilweise", "nein"][Math.floor(Math.random() * 3)],
          beschreibung: "Lasttest",
          verantwortlich: "",
          termin: null,
          begruendung: "",
          geprueftAm: null,
          version: u ? u.version : 0,
        }),
        {
          ...h,
          tags: { name: "schreiben" },
          responseCallback: http.expectedStatuses(200, 409),
        },
      );
      // 409: another virtual user documented the same requirement first.
      check(res, { "umsetzung 200/409": (r) => r.status === 200 || r.status === 409 });
    }
  }
  // Think time; also keeps each token below its 300 requests per minute.
  sleep(2);
}
