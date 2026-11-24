-- Rename stored marketplace copy from Sellbility to Product Exit.
-- Applied migrations are checksummed, so the original rows stay as written
-- and this migration publishes the new wording.
--
-- Legal versions that are already published are immutable. The live copies
-- are new versions of the placeholder documents. Re-acceptance is not
-- required: this is a name change, and the copy is still the placeholder
-- counsel replaces before launch.

UPDATE category_pages
SET intro = replace(replace(intro, 'Sellbility', 'Product Exit'), 'sellbility', 'productexit'),
    updated_at = now()
WHERE intro LIKE '%Sellbility%' OR intro LIKE '%sellbility%';

UPDATE email_templates
SET subject = replace(replace(subject, 'Sellbility', 'Product Exit'), 'sellbility', 'productexit'),
    body = replace(replace(body, 'Sellbility', 'Product Exit'), 'sellbility', 'productexit'),
    updated_at = now()
WHERE subject LIKE '%ellbility%' OR body LIKE '%ellbility%';

UPDATE notifications
SET title = replace(replace(title, 'Sellbility', 'Product Exit'), 'sellbility', 'productexit'),
    body = replace(replace(body, 'Sellbility', 'Product Exit'), 'sellbility', 'productexit')
WHERE title LIKE '%ellbility%' OR body LIKE '%ellbility%';

INSERT INTO legal_documents (kind, version, body_markdown, effective_at, published_at, requires_reacceptance)
SELECT d.kind,
       (SELECT MAX(version) + 1 FROM legal_documents x WHERE x.kind = d.kind),
       replace(replace(d.body_markdown, 'Sellbility', 'Product Exit'), 'sellbility', 'productexit'),
       now(),
       now(),
       false
FROM legal_documents d
WHERE d.published_at IS NOT NULL
  AND d.version = (
      SELECT MAX(p.version) FROM legal_documents p
      WHERE p.kind = d.kind AND p.published_at IS NOT NULL
  )
  AND (d.body_markdown LIKE '%Sellbility%' OR d.body_markdown LIKE '%sellbility%');
