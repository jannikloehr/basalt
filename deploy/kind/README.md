# Installationstest in kind

`deploy/kind/test.sh` installiert Grisma so, wie es ein Betreiber tut, in einen lokalen Kubernetes-Cluster und prüft das Ergebnis:

- kind mit **Calico**, damit NetworkPolicies durchgesetzt werden
- **ingress-nginx** mit TLS (selbst signiert)
- **CloudNativePG** mit dem Rollenmodell aus [docs/betrieb.md](../../docs/betrieb.md) und TLS `verify-full`
- **Keycloak** mit dem Produktiv-Realm (`deploy/keycloak/grc-realm.json`, ohne Nutzer). Für den Test kommen eine Person mit `grc-admin` und der Passwort-Grant hinzu.
- Grisma per Helm mit lokal gebauten Images, zwei API-Replikas

Geprüft wird:
- beide API-Pods sind bereit, kein Init-Container wurde neu gestartet (parallele Migration);
- die Weboberfläche ist über TLS erreichbar;
- die API lehnt Anfragen ohne Token ab, akzeptiert ein Keycloak-Token und meldet die ausstehende Ersteinrichtung;
- Gotenberg erreicht nichts im Netz (NetworkPolicy).

```sh
deploy/kind/test.sh          # baut auf, prüft, räumt ab
deploy/kind/test.sh --keep   # Cluster bleibt stehen: https://grisma.localtest.me:8443
```

Voraussetzungen: Docker (mindestens 4 GB RAM), kind, kubectl, helm, curl, openssl, jq.
