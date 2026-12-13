/** Loads a code chunk; if it is gone (a redeploy replaced the hashed
 * files while the old index.html was still open), reloads the page once
 * instead of leaving a blank area. */
export function nachladen<T>(laden: () => Promise<T>): () => Promise<T> {
  return () =>
    laden().catch((e: unknown) => {
      const schluessel = "basalt-nachgeladen";
      if (!sessionStorage.getItem(schluessel)) {
        sessionStorage.setItem(schluessel, "1");
        window.location.reload();
        return new Promise<T>(() => {}); // the reload takes over
      }
      throw e;
    });
}

/** Called once the app runs: a later stale chunk may reload again. */
export function nachladenZuruecksetzen() {
  sessionStorage.removeItem("basalt-nachgeladen");
}
