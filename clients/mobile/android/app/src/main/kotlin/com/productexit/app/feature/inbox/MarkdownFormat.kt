package com.productexit.app.feature.inbox

import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.input.TextFieldValue

/** A button of the formatting bar: markdown put around the selection, or before its lines. */
enum class MarkdownFormat(val label: String, private val mark: String = "") {
    Bold("Bold", "**"),
    Italic("Italic", "*"),
    Link("Link"),
    BulletedList("Bulleted list"),
    NumberedList("Numbered list"),
    Quote("Quote"),
    Code("Code", "`");

    /** With nothing selected, the marks go in at the cursor, with the cursor between them. */
    fun apply(value: TextFieldValue): TextFieldValue {
        val (text, lower, upper) = Triple(value.text, value.selection.min, value.selection.max)
        val selected = text.substring(lower, upper)
        val before = text.substring(0, lower)
        val after = text.substring(upper)
        return when (this) {
            Bold, Italic, Code -> wrap(before, selected, after)
            Link -> {
                // The words stay; the address is selected to be typed over.
                val words = selected.ifEmpty { "link" }
                val start = lower + words.length + 3
                TextFieldValue("$before[$words](https://)$after", TextRange(start, start + "https://".length))
            }
            BulletedList, NumberedList, Quote -> markLines(text, lower, upper)
        }
    }

    private fun wrap(before: String, selected: String, after: String): TextFieldValue {
        // Already marked: take the marks away. With stars, bold is two and italic one, so "***" is both.
        val around = if (selected.isEmpty()) 0 else {
            minOf(before.takeLastWhile { it == mark[0] }.length, after.takeWhile { it == mark[0] }.length)
        }
        val isMarked = when (this) {
            Italic -> around == 1 || around >= 3
            Bold -> around >= 2
            else -> around >= 1
        }
        val start = if (isMarked) before.length - mark.length else before.length + mark.length
        val range = TextRange(start, start + selected.length)
        return if (isMarked) TextFieldValue(before.dropLast(mark.length) + selected + after.drop(mark.length), range)
        else TextFieldValue(before + mark + selected + mark + after, range)
    }

    /** Marks every line the selection touches, each on its own. */
    private fun markLines(text: String, lower: Int, upper: Int): TextFieldValue {
        val start = text.lastIndexOf('\n', lower - 1) + 1
        val end = text.indexOf('\n', upper).let { if (it < 0) text.length else it }
        val marked = text.substring(start, end).split('\n').mapIndexed { index, line ->
            when (this) {
                NumberedList -> "${index + 1}. $line"
                Quote -> "> $line"
                else -> "- $line"
            }
        }.joinToString("\n")
        // A list wants a blank line before it, or it joins the paragraph above.
        val gap = if (start > 0 && !(start >= 2 && text[start - 2] == '\n')) "\n" else ""
        return TextFieldValue(text.substring(0, start) + gap + marked + text.substring(end), TextRange(start + gap.length + marked.length))
    }
}
