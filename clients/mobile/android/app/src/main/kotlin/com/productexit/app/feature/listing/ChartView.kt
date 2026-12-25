package com.productexit.app.feature.listing

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import com.productexit.app.feature.common.ButtonKind
import com.productexit.app.feature.common.ErrorText
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.PeCard
import com.productexit.app.feature.common.SectionTitle

@Composable
fun MrrCard(chart: MrrChart, export: ExportState, onExport: () -> Unit) = PeCard {
    var index by rememberSaveable { mutableIntStateOf(0) }
    val view = chart.views[index.coerceIn(chart.views.indices)]
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    val small = MaterialTheme.typography.bodySmall
    Gap {
        SectionTitle(chart.title)
        SourceLine(chart.source)
        if (chart.views.size > 1) {
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                chart.views.forEachIndexed { i, it -> FilterChip(it === view, { index = i }, { Text(it.label) }) }
            }
        }
        val colors = seriesColors(view.series.size)
        Bars(view, chart, colors)
        if (view.series.size > 1) {
            FlowRow(Modifier.clearAndSetSemantics {}, horizontalArrangement = Arrangement.spacedBy(16.dp)) {
                view.series.forEachIndexed { i, name ->
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        Box(Modifier.size(10.dp).background(colors[i], RoundedCornerShape(2.dp)))
                        Text(name, style = small, color = muted)
                    }
                }
            }
        }
        Text(view.summary, style = MaterialTheme.typography.bodyMedium)
        view.note?.let { Text(it, style = small, color = muted) }
        Text(chart.verifiedMonths, style = small, color = muted)
        if (chart.caveats.isNotEmpty()) {
            Text("How to read these figures", style = MaterialTheme.typography.titleSmall)
            chart.caveats.forEach { Text(it, style = small, color = muted) }
        }
        if (chart.canExport) {
            PeButton("Export CSV", onExport, kind = ButtonKind.Outline, busy = export.working)
            ErrorText(export.problem)
        }
    }
}

@Composable
private fun seriesColors(count: Int): List<Color> {
    val brand = MaterialTheme.colorScheme.primary
    return when (count) {
        1 -> listOf(brand)
        3 -> listOf(brand, Color(0xFF94A3B8), Color(0xFF10946B))
        else -> listOf(brand, Color(0xFF9F8BF5), Color(0xFFE08A1E), Color(0xFFD64545))
    }
}

/** A column for each month. TalkBack goes through them one by one, with the month's figures in words. */
@Composable
private fun Bars(view: MrrChart.View, chart: MrrChart, colors: List<Color>) {
    val sums = view.months.map { month ->
        val values = month.values.filterNotNull()
        if (view.stacked) values.filter { it > 0 }.sum() to values.filter { it < 0 }.sum()
        else maxOf(0, values.maxOrNull() ?: 0) to minOf(0, values.minOrNull() ?: 0)
    }
    val top = sums.maxOf { it.first }
    val bottom = sums.minOf { it.second }
    val line = MaterialTheme.colorScheme.outlineVariant
    val label = MaterialTheme.typography.labelSmall
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    Column {
        Text(chart.axisLabel(top), Modifier.clearAndSetSemantics {}, style = label, color = muted)
        Row(Modifier.fillMaxWidth().height(160.dp).padding(vertical = 4.dp)) {
            view.months.forEach { month ->
                Box(
                    Modifier.weight(1f).fillMaxHeight().semantics { contentDescription = month.spoken }
                        .drawBehind { bars(month, view.stacked, top, bottom, colors, line) },
                )
            }
        }
        if (bottom < 0) Text(chart.axisLabel(bottom), Modifier.clearAndSetSemantics {}, style = label, color = muted)
        Row(Modifier.fillMaxWidth().clearAndSetSemantics {}, Arrangement.SpaceBetween) {
            Text(view.months.first().label, style = label, color = muted)
            Text(view.months.last().label, style = label, color = muted)
        }
    }
}

private fun DrawScope.bars(month: MrrChart.Month, stacked: Boolean, top: Long, bottom: Long, colors: List<Color>, line: Color) {
    val scale = size.height / (top - bottom).coerceAtLeast(1)
    val zero = top * scale
    drawLine(line, Offset(0f, zero), Offset(size.width, zero), 1.dp.toPx())
    val gap = size.width * 0.12f
    val count = if (stacked) 1 else month.values.size
    val width = (size.width - 2 * gap) / count
    var up = zero
    var down = zero
    month.values.forEachIndexed { i, value ->
        if (value == null || value == 0L) return@forEachIndexed
        val height = kotlin.math.abs(value) * scale
        val y = if (value > 0) (if (stacked) up else zero) - height else if (stacked) down else zero
        if (value > 0) up -= height else down += height
        drawRect(colors[i], Offset(gap + if (stacked) 0f else i * width, y), Size(width, height), alpha = if (month.faded) 0.45f else 1f)
    }
}
