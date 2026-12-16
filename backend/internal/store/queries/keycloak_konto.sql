-- name: CreateKeycloakKonto :exec
INSERT INTO keycloak_konto (tenant_id, keycloak_id, username, angelegt_von)
VALUES (@tenant_id, @keycloak_id, @username, @angelegt_von)
ON CONFLICT (tenant_id, keycloak_id) DO NOTHING;

-- name: ListKeycloakKonten :many
SELECT keycloak_id FROM keycloak_konto WHERE tenant_id = @tenant_id;
