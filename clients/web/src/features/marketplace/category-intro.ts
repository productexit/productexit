/** A category intro is plain text; a blank line starts a new paragraph (server: service.IntroParagraphs). */
export function introParagraphs(intro: string): string[] {
  return intro.split(/\n\s*\n/).map((p) => p.replace(/\s+/g, ' ').trim()).filter((p) => p !== '')
}
