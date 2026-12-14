-- Rollback helper for Phase 2 step 2 (e) users (NOT applied automatically).
--
-- A release with the docsplit users change stores most users only in
-- records.app_user / records.membership; the document body keeps the rest.
-- A release from before the change reads users only from the body, so
-- before rolling back to it, with every replica stopped, run this once to
-- put every table-held user back into the body. It is idempotent: users
-- already in the body are left as they are.
BEGIN;
SELECT revision FROM records.platform_document WHERE id = 'state' FOR UPDATE;
WITH ranked AS (
 SELECT COALESCE(NULLIF(u.detail->>'doc_id', ''), u.id) AS doc_id,
        (u.detail - 'doc_id' - 'doc_rev')
          || jsonb_build_object('id', COALESCE(NULLIF(u.detail->>'doc_id', ''), u.id), 'org_id', u.home_tenant_id,
                                'email', u.email, 'password_hash', u.password_hash,
                                'name', COALESCE(u.detail->>'name', u.name)) AS doc,
        row_number() OVER (PARTITION BY COALESCE(NULLIF(u.detail->>'doc_id', ''), u.id)
                           ORDER BY (u.detail->>'doc_rev')::bigint DESC, (u.id = COALESCE(NULLIF(u.detail->>'doc_id', ''), u.id)) DESC) AS rn
 FROM records.app_user u
 JOIN records.membership m ON m.user_id = u.id AND m.tenant_id = u.home_tenant_id
 WHERE u.detail ? 'doc_rev'
)
UPDATE records.platform_document p
SET body = jsonb_set(p.body, '{users}',
      COALESCE((SELECT jsonb_object_agg(r.doc_id, r.doc) FROM ranked r
                WHERE r.rn = 1 AND (p.body->'orgs') ? (r.doc->>'org_id')), '{}'::jsonb)
      || COALESCE(NULLIF(p.body->'users', 'null'::jsonb), '{}'::jsonb)),
    revision = revision + 1, updated_at = now()
WHERE p.id = 'state';
COMMIT;
