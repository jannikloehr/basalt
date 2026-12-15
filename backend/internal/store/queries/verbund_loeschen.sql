-- Contents of a Informationsverbund, deleted before the Verbund itself.
-- Every row deletion is recorded by the audit triggers.

-- name: DeleteVerbundTisaxLabel :exec
DELETE FROM tisax_label WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;
-- name: DeleteVerbundTisax :exec
DELETE FROM tisax_bewertung WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;
-- name: DeleteVerbundSoa :exec
DELETE FROM soa_eintrag WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;
-- name: DeleteVerbundBia :exec
DELETE FROM bia WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;
-- name: DeleteVerbundBcmRessourcen :exec
DELETE FROM bcm_ressource WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;
-- name: DeleteVerbundRisiken :exec
DELETE FROM risiko WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;
-- name: DeleteVerbundRisikoObjekte :exec
DELETE FROM risiko_objekt WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;
-- name: DeleteVerbundUmsetzung :exec
DELETE FROM umsetzung WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;
-- name: DeleteVerbundBausteinAusschluesse :exec
DELETE FROM baustein_ausschluss WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;
-- name: DeleteVerbundAusnahmen :exec
DELETE FROM modellierung_ausnahme WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;
-- name: DeleteVerbundKataloge :exec
DELETE FROM verbund_katalog WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;
-- name: DeleteVerbundNetzplan :exec
DELETE FROM netzplan_layout WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;
-- name: DeleteVerbundBeziehungen :exec
DELETE FROM beziehung WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;
-- name: DeleteVerbundSchutzbedarf :exec
DELETE FROM schutzbedarf WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;
-- name: DeleteVerbundZielobjekte :exec
DELETE FROM zielobjekt WHERE tenant_id = @tenant_id AND verbund_id = @verbund_id;

-- name: VerbundInhalt :one
SELECT (SELECT count(*) FROM zielobjekt z WHERE z.tenant_id = @tenant_id AND z.verbund_id = @verbund_id)::int AS zielobjekte,
       (SELECT count(*) FROM beziehung b WHERE b.tenant_id = @tenant_id AND b.verbund_id = @verbund_id)::int AS beziehungen,
       (SELECT count(*) FROM umsetzung u WHERE u.tenant_id = @tenant_id AND u.verbund_id = @verbund_id)::int AS umsetzungen,
       (SELECT count(*) FROM risiko r WHERE r.tenant_id = @tenant_id AND r.verbund_id = @verbund_id)::int AS risiken,
       (SELECT count(*) FROM verbund_stand s WHERE s.tenant_id = @tenant_id AND s.verbund_id = @verbund_id)::int AS staende;
