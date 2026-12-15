-- +goose Up
-- Row-level security without a function call per row. The Verbund
-- policies called verbund_sichtbar(verbund_id), verbund_schreibbar(…) and
-- verbund_regelwerk(…) for every row; PostgreSQL never inlines SQL
-- functions with a sub-select, so each row ran its own query against
-- informationsverbund (about 0.1 ms: 10,000 objects ≈ 1 s for people
-- without access to all Verbünde). The same condition written into the
-- policy becomes one hashed sub-plan per statement.
--
-- Same meaning as before: the sub-select on informationsverbund is subject
-- to its own policies (tenant, restricted Verbünde), exactly like the
-- functions, which run with the caller's rights. ALTER POLICY keeps the
-- policies RESTRICTIVE. The functions stay for queries that use them.
-- +goose StatementBegin
DO $$
DECLARE
    p record;
    sichtbar   constant text := '(verbund_alle() OR verbund_id IN (SELECT i.id FROM public.informationsverbund i))';
    schreibbar constant text := '(verbund_alle() OR verbund_id IN (SELECT i.id FROM public.informationsverbund i WHERE public.verbund_zugriff(i.id, i.zugriff_beschraenkt, true)))';
    -- \1 = Regelwerk, \2 = schreiben
    regelwerk  constant text := '(verbund_alle() OR verbund_id IN (SELECT i.id FROM public.informationsverbund i WHERE NOT i.zugriff_beschraenkt OR EXISTS (SELECT 1 FROM public.meine_verbund_rechte() r WHERE r.verbund_id = i.id AND (NOT \2 OR r.zugriff = ''bearbeiten'') AND (r.regelwerke = ''{}'' OR ''\1'' = ANY (r.regelwerke)))))';
    neu text;
    sql text;
BEGIN
    FOR p IN
        SELECT schemaname, tablename, policyname, qual, with_check FROM pg_policies
        WHERE schemaname = 'public'
          AND coalesce(qual, '') || coalesce(with_check, '') ~ 'verbund_(sichtbar|schreibbar|regelwerk)\('
    LOOP
        sql := format('ALTER POLICY %I ON %I.%I', p.policyname, p.schemaname, p.tablename);
        FOREACH neu IN ARRAY ARRAY['USING', 'WITH CHECK'] LOOP
            CONTINUE WHEN (CASE neu WHEN 'USING' THEN p.qual ELSE p.with_check END) IS NULL;
            sql := sql || ' ' || neu || ' (' || regexp_replace(regexp_replace(regexp_replace(
                CASE neu WHEN 'USING' THEN p.qual ELSE p.with_check END,
                '^verbund_sichtbar\(verbund_id\)$', sichtbar),
                '^verbund_schreibbar\(verbund_id\)$', schreibbar),
                '^verbund_regelwerk\(verbund_id, ''(\w+)''::text, (true|false)\)$', regelwerk) || ')';
        END LOOP;
        EXECUTE sql;
    END LOOP;
    IF EXISTS (SELECT 1 FROM pg_policies WHERE coalesce(qual, '') || coalesce(with_check, '') ~ 'verbund_(sichtbar|schreibbar|regelwerk)\(') THEN
        RAISE EXCEPTION 'policy with an unexpected form still calls a function per row';
    END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
DECLARE
    p record;
    f text;
    sql text;
BEGIN
    FOR p IN
        SELECT schemaname, tablename, policyname, qual, with_check FROM pg_policies
        WHERE schemaname = 'public' AND policyname ~ '^(verbund|regelwerk)_'
          AND coalesce(qual, '') || coalesce(with_check, '') ~ 'verbund_alle\(\) OR \(?verbund_id IN'
    LOOP
        IF p.policyname LIKE 'regelwerk_%' THEN
            f := format('verbund_regelwerk(verbund_id, %L, %s)',
                        (regexp_match(coalesce(p.qual, p.with_check), '''(\w+)''::text = ANY'))[1],
                        CASE WHEN p.policyname = 'regelwerk_lesen' THEN 'false' ELSE 'true' END);
        ELSIF p.policyname = 'verbund_lesen' OR (p.tablename = 'verbund_weitergabe' AND p.policyname = 'verbund_einfuegen') THEN
            f := 'verbund_sichtbar(verbund_id)';
        ELSE
            f := 'verbund_schreibbar(verbund_id)';
        END IF;
        sql := format('ALTER POLICY %I ON %I.%I', p.policyname, p.schemaname, p.tablename);
        IF p.qual IS NOT NULL THEN sql := sql || ' USING (' || f || ')'; END IF;
        IF p.with_check IS NOT NULL THEN sql := sql || ' WITH CHECK (' || f || ')'; END IF;
        EXECUTE sql;
    END LOOP;
END
$$;
-- +goose StatementEnd
