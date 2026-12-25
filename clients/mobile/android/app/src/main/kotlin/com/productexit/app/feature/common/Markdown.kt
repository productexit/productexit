package com.productexit.app.feature.common

import androidx.compose.foundation.background
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.LinkAnnotation
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextLinkStyles
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.withLink
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import com.productexit.app.ui.LocalNavigator
import org.commonmark.ext.autolink.AutolinkExtension
import org.commonmark.ext.gfm.strikethrough.Strikethrough
import org.commonmark.ext.gfm.strikethrough.StrikethroughExtension
import org.commonmark.ext.gfm.tables.TableBody
import org.commonmark.ext.gfm.tables.TableBlock
import org.commonmark.ext.gfm.tables.TableCell
import org.commonmark.ext.gfm.tables.TableHead
import org.commonmark.ext.gfm.tables.TableRow
import org.commonmark.ext.gfm.tables.TablesExtension
import org.commonmark.node.BlockQuote
import org.commonmark.node.BulletList
import org.commonmark.node.Code
import org.commonmark.node.Emphasis
import org.commonmark.node.FencedCodeBlock
import org.commonmark.node.HardLineBreak
import org.commonmark.node.Heading
import org.commonmark.node.HtmlBlock
import org.commonmark.node.HtmlInline
import org.commonmark.node.Image
import org.commonmark.node.IndentedCodeBlock
import org.commonmark.node.Link
import org.commonmark.node.ListItem
import org.commonmark.node.Node
import org.commonmark.node.OrderedList
import org.commonmark.node.Paragraph
import org.commonmark.node.SoftLineBreak
import org.commonmark.node.StrongEmphasis
import org.commonmark.node.Text as TextNode
import org.commonmark.node.ThematicBreak
import org.commonmark.parser.Parser

/** Formatted words in a block. */
data class Span(
    val text: String,
    val bold: Boolean = false,
    val italic: Boolean = false,
    val strike: Boolean = false,
    val code: Boolean = false,
    val link: String? = null,
)

/** One block of markdown, to draw under the one before it. */
sealed interface MarkdownBlock {
    val quoted: Boolean

    data class Title(val level: Int, val spans: List<Span>, override val quoted: Boolean) : MarkdownBlock
    data class Body(val spans: List<Span>, override val quoted: Boolean) : MarkdownBlock

    /** [marker] is null for a further paragraph of the same item. */
    data class Item(val marker: String?, val depth: Int, val spans: List<Span>, override val quoted: Boolean) : MarkdownBlock
    data class Preformatted(val text: String, override val quoted: Boolean) : MarkdownBlock
    data class Table(val header: List<List<Span>>, val rows: List<List<List<Span>>>, override val quoted: Boolean) : MarkdownBlock
    data class Rule(override val quoted: Boolean) : MarkdownBlock
}

/**
 * Markdown as the website shows it: never images, since a remote image would tell its host who read the text,
 * and never raw HTML, which shows as the text it is.
 */
object Markdown {
    private val parser = Parser.builder()
        .extensions(listOf(TablesExtension.create(), AutolinkExtension.create(), StrikethroughExtension.create()))
        .build()

    /** Schemes a link may have. Anything else keeps its words, without the link. Addresses on this site start with a slash. */
    private val schemes = listOf("http://", "https://", "mailto:")

    fun parse(markdown: String): List<MarkdownBlock> {
        val out = mutableListOf<MarkdownBlock>()
        children(parser.parse(markdown)) { block(it, out, quoted = false, depth = 0) }
        return out
    }

    /** One plain line, at most [limit] characters. */
    fun preview(markdown: String, limit: Int = 90): String {
        val text = markdown
            .replace(Regex("```[\\s\\S]*?```"), " code ")
            .replace(Regex("!?\\[([^\\]]*)\\]\\([^)]*\\)"), "$1")
            .replace(Regex("(?m)^\\s{0,3}(#{1,6}|>|[-*+]|\\d+\\.)\\s+"), "")
            .replace(Regex("[*_`~]"), "")
            .replace(Regex("\\s+"), " ")
            .trim()
        return if (text.length <= limit) text else text.take(limit - 1).trim() + "…"
    }

    private fun block(node: Node, out: MutableList<MarkdownBlock>, quoted: Boolean, depth: Int) {
        when (node) {
            is Heading -> spans(node).ifShown { out += MarkdownBlock.Title(node.level, it, quoted) }
            is Paragraph -> spans(node).ifShown { out += MarkdownBlock.Body(it, quoted) }
            is BlockQuote -> children(node) { block(it, out, quoted = true, depth) }
            is BulletList -> children(node) { item(it, "•", out, quoted, depth) }
            is OrderedList -> {
                var number = node.markerStartNumber ?: 1
                children(node) { item(it, "${number++}.", out, quoted, depth) }
            }
            is FencedCodeBlock -> out += MarkdownBlock.Preformatted(node.literal.trimEnd('\n'), quoted)
            is IndentedCodeBlock -> out += MarkdownBlock.Preformatted(node.literal.trimEnd('\n'), quoted)
            is HtmlBlock -> out += MarkdownBlock.Body(listOf(Span(node.literal)), quoted)
            is ThematicBreak -> out += MarkdownBlock.Rule(quoted)
            is TableBlock -> out += table(node, quoted)
            else -> children(node) { block(it, out, quoted, depth) }
        }
    }

    private fun item(item: Node, marker: String, out: MutableList<MarkdownBlock>, quoted: Boolean, depth: Int) {
        if (item !is ListItem) return
        var unused: String? = marker
        children(item) {
            if (it is Paragraph) {
                out += MarkdownBlock.Item(unused, depth, spans(it), quoted)
                unused = null
            } else {
                block(it, out, quoted, depth + 1)
            }
        }
    }

    private fun table(table: TableBlock, quoted: Boolean): MarkdownBlock.Table {
        var header = emptyList<List<Span>>()
        val rows = mutableListOf<List<List<Span>>>()
        fun cells(row: Node) = buildList { children(row) { if (it is TableCell) add(spans(it)) } }
        children(table) { part ->
            children(part) { row ->
                if (row is TableRow) {
                    if (part is TableHead) header = cells(row)
                    if (part is TableBody) rows += cells(row)
                }
            }
        }
        return MarkdownBlock.Table(header, rows, quoted)
    }

    private fun spans(node: Node): List<Span> = buildList { children(node) { inline(it, Span(""), this) } }

    private fun inline(node: Node, style: Span, out: MutableList<Span>) {
        when (node) {
            is TextNode -> out += style.copy(text = node.literal)
            is Code -> out += style.copy(text = node.literal, code = true)
            is SoftLineBreak -> out += style.copy(text = " ")
            is HardLineBreak -> out += style.copy(text = "\n")
            is HtmlInline -> out += style.copy(text = node.literal)
            is Image -> Unit
            is Emphasis -> children(node) { inline(it, style.copy(italic = true), out) }
            is StrongEmphasis -> children(node) { inline(it, style.copy(bold = true), out) }
            is Strikethrough -> children(node) { inline(it, style.copy(strike = true), out) }
            is Link -> {
                val url = node.destination.trim()
                val ok = schemes.any { url.startsWith(it, ignoreCase = true) } || (url.startsWith("/") && !url.startsWith("//"))
                children(node) { inline(it, if (ok) style.copy(link = url) else style, out) }
            }
            else -> children(node) { inline(it, style, out) }
        }
    }

    private inline fun children(node: Node, action: (Node) -> Unit) {
        var child = node.firstChild
        while (child != null) {
            val next = child.next
            action(child)
            child = next
        }
    }

    private inline fun List<Span>.ifShown(action: (List<Span>) -> Unit) {
        if (any { it.text.isNotBlank() }) action(this)
    }
}

/** Opens the links in markdown some other way than the navigator does, such as inside a dialog. */
val LocalOnLink = staticCompositionLocalOf<((String) -> Unit)?> { null }

/** Draws markdown. Links open in the app when it has the page, else in the browser. */
@Composable
fun MarkdownText(markdown: String, modifier: Modifier = Modifier, style: TextStyle = MaterialTheme.typography.bodyLarge) {
    val blocks = remember(markdown) { Markdown.parse(markdown) }
    Column(modifier, verticalArrangement = Arrangement.spacedBy(12.dp)) {
        blocks.forEach { block ->
            if (block.quoted) {
                Row(Modifier.height(IntrinsicSize.Min)) {
                    Column(Modifier.width(3.dp).fillMaxHeight().background(MaterialTheme.colorScheme.outlineVariant)) {}
                    Column(Modifier.padding(start = 12.dp)) { Block(block, style.copy(color = MaterialTheme.colorScheme.onSurfaceVariant)) }
                }
            } else {
                Block(block, style)
            }
        }
    }
}

@Composable
private fun Block(block: MarkdownBlock, style: TextStyle) {
    val type = MaterialTheme.typography
    when (block) {
        is MarkdownBlock.Title -> Text(
            styled(block.spans),
            Modifier.padding(top = 8.dp).semantics { heading() },
            style = when (block.level) {
                1 -> type.headlineSmall
                2 -> type.titleLarge
                else -> type.titleMedium
            },
            fontWeight = FontWeight.Bold,
        )
        is MarkdownBlock.Body -> Text(styled(block.spans), style = style)
        is MarkdownBlock.Item -> Row(Modifier.padding(start = (block.depth * 20).dp)) {
            Text(block.marker.orEmpty(), Modifier.widthIn(min = 24.dp), style = style)
            Text(styled(block.spans), style = style)
        }
        is MarkdownBlock.Preformatted -> Text(
            block.text,
            Modifier
                .fillMaxWidth()
                .background(MaterialTheme.colorScheme.surfaceContainerHigh, MaterialTheme.shapes.small)
                .horizontalScroll(rememberScrollState())
                .padding(12.dp),
            style = style.copy(fontFamily = FontFamily.Monospace),
        )
        is MarkdownBlock.Table -> Column(Modifier.fillMaxWidth()) {
            Cells(block.header, style.copy(fontWeight = FontWeight.Bold))
            block.rows.forEach { row ->
                HorizontalDivider()
                Cells(row, style)
            }
        }
        is MarkdownBlock.Rule -> HorizontalDivider()
    }
}

@Composable
private fun Cells(cells: List<List<Span>>, style: TextStyle) {
    Row(Modifier.fillMaxWidth().padding(vertical = 8.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        cells.forEach { Text(styled(it), Modifier.weight(1f), style = style) }
    }
}

@Composable
private fun styled(spans: List<Span>): AnnotatedString {
    val onLink = LocalOnLink.current ?: LocalNavigator.current::openUrl
    val linkColor = MaterialTheme.colorScheme.primary
    val codeColor = MaterialTheme.colorScheme.surfaceContainerHigh
    return remember(spans, linkColor, onLink) {
        buildAnnotatedString {
            spans.forEach { span ->
                val look = SpanStyle(
                    fontWeight = if (span.bold) FontWeight.Bold else null,
                    fontStyle = if (span.italic) FontStyle.Italic else null,
                    textDecoration = if (span.strike) TextDecoration.LineThrough else null,
                    fontFamily = if (span.code) FontFamily.Monospace else null,
                    background = if (span.code) codeColor else androidx.compose.ui.graphics.Color.Unspecified,
                )
                val url = span.link
                if (url == null) {
                    withStyle(look) { append(span.text) }
                } else {
                    val styles = TextLinkStyles(SpanStyle(color = linkColor, textDecoration = TextDecoration.Underline))
                    withLink(LinkAnnotation.Clickable(url, styles) { onLink(url) }) { withStyle(look) { append(span.text) } }
                }
            }
        }
    }
}
