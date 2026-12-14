// Writes .gz next to text assets of dist/ so nginx serves them with
// gzip_static (no compression work per request). Run after `vite build`.
import { readdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { constants, gzipSync } from "node:zlib";

let n = 0;
const walk = (dir) => {
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    const f = e.name;
    const p = join(dir, f);
    if (e.isDirectory()) walk(p);
    else if (/\.(js|css|html|svg|json|txt|md)$/.test(f)) {
      // Read once and decide on the content read (no check-then-use).
      const inhalt = readFileSync(p);
      if (inhalt.length <= 1024) continue;
      writeFileSync(p + ".gz", gzipSync(inhalt, { level: constants.Z_BEST_COMPRESSION }));
      n++;
    }
  }
};
walk(process.argv[2] ?? "dist");
console.log(`vorkomprimiert: ${n} Dateien`);
