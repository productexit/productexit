package com.productexit.app.feature.common

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class MarkdownTest {
    @Test
    fun `blocks and styles`() {
        val blocks = Markdown.parse("## Hi\n\nSome **bold** and `code`.\n\n- one\n- two\n  1. deep\n\n> said\n\n---")
        assertEquals(MarkdownBlock.Title(2, listOf(Span("Hi")), false), blocks[0])
        assertEquals(
            MarkdownBlock.Body(listOf(Span("Some "), Span("bold", bold = true), Span(" and "), Span("code", code = true), Span(".")), false),
            blocks[1],
        )
        assertEquals(listOf("•" to 0, "•" to 0, "1." to 1), blocks.filterIsInstance<MarkdownBlock.Item>().map { it.marker to it.depth })
        assertEquals(MarkdownBlock.Body(listOf(Span("said")), quoted = true), blocks[5])
        assertEquals(MarkdownBlock.Rule(false), blocks[6])
    }

    @Test
    fun `images are dropped and HTML is only text`() {
        assertTrue(Markdown.parse("![x](https://evil.test/a.png)").isEmpty())
        assertEquals("<script>alert(1)</script>", (Markdown.parse("<script>alert(1)</script>").single() as MarkdownBlock.Body).spans.single().text.trim())
    }

    @Test
    fun `only safe links are links, and bare addresses become links`() {
        fun links(text: String) = (Markdown.parse(text).single() as MarkdownBlock.Body).spans.mapNotNull { it.link }
        assertEquals(listOf("https://example.com"), links("see https://example.com now"))
        assertEquals(listOf("/legal/fees"), links("[fees](/legal/fees)"))
        assertEquals(emptyList<String>(), links("[x](javascript:alert) [y](//evil.test) [z](intent://a)"))
    }

    @Test
    fun `tables`() {
        val table = Markdown.parse("| A | B |\n|---|---|\n| 1 | 2 |").single() as MarkdownBlock.Table
        assertEquals(listOf("A", "B"), table.header.map { it.single().text })
        assertEquals(listOf(listOf("1", "2")), table.rows.map { row -> row.map { it.single().text } })
    }

    @Test
    fun `the inbox shows one plain line`() {
        assertEquals("Hello there link code end", Markdown.preview("# Hello **there**\n[link](https://a.b) ```x``` end"))
        assertEquals(90, Markdown.preview("a".repeat(200)).length)
    }
}
