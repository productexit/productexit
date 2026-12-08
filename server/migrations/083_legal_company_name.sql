-- Product Exit is a service of Lextures LLC. Fill the [COMPANY LEGAL NAME]
-- blank in the unpublished legal drafts (Terms, Privacy, Acceptable Use,
-- Cookies). Published versions are immutable and are left alone; the other
-- blanks ([ENTITY TYPE AND PLACE OF FORMATION], [REGISTERED ADDRESS], ...) are
-- still open, so LegalService.Publish keeps refusing them until they are filled.
UPDATE legal_documents
   SET body_markdown = replace(body_markdown, '[COMPANY LEGAL NAME]', 'Lextures LLC')
 WHERE published_at IS NULL
   AND body_markdown LIKE '%[COMPANY LEGAL NAME]%';
