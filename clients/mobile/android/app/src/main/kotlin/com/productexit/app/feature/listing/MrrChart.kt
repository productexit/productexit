package com.productexit.app.feature.listing

import com.productexit.app.model.Stage
import java.math.BigDecimal
import java.math.RoundingMode
import java.time.LocalDate
import kotlin.math.abs

/** The listing's monthly figures as charts, with the website's rules for when each is offered (`mrr-chart.tsx`). */
class MrrChart internal constructor(
    val title: String,
    val source: ListingContent.Source,
    /** MRR first, then the others the figures allow. */
    val views: List<View>,
    /** Which months a connector supplied. */
    val verifiedMonths: String,
    /** Known limits of the connector's figures. */
    val caveats: List<String>,
    /** Pro buyers and the seller can download every month. */
    val canExport: Boolean,
    private val say: Say,
) {
    /**
     * @param stacked the series of a month sit on each other, not side by side
     * @param summary the chart in words: its caption, and what TalkBack reads
     */
    data class View(
        val label: String,
        val series: List<String>,
        val stacked: Boolean,
        val months: List<Month>,
        val summary: String,
        val note: String? = null,
    )

    /**
     * @param values one per series, below zero to draw below the baseline. Null when it isn't known.
     * @param faded the seller typed it in, so it is drawn lighter
     */
    data class Month(val label: String, val spoken: String, val values: List<Long?>, val faded: Boolean = false)

    /** "$4K". */
    fun axisLabel(cents: Long): String = say.axis(cents)
}

/** Null before revenue, or with fewer than two months. */
internal fun mrrChart(d: ListingDetail, say: Say, source: ListingContent.Source): MrrChart? {
    val points = d.mrrHistory.mapNotNull { p -> runCatching { LocalDate.parse(p.period.take(10)) }.getOrNull()?.let { it to p } }
    if (d.stage != Stage.PostRevenue || points.size < 2) return null
    return MrrChart(
        title = "MRR, last ${points.size} months",
        source = source,
        views = listOfNotNull(mrrView(points, say), movementView(points, say), profitView(points, d.metrics.monthlyCostsCents, say)),
        verifiedMonths = verifiedMonths(points, say),
        caveats = d.mrrCaveats.mapNotNull(::caveat),
        canExport = d.proViewer || d.viewer?.isSeller == true,
        say = say,
    )
}

private typealias Points = List<Pair<LocalDate, ListingDetail.MrrPoint>>

private fun mrrView(points: Points, say: Say): MrrChart.View {
    val (firstMonth, first) = points.first()
    val (lastMonth, last) = points.last()
    val change = when {
        first.mrrCents <= 0 -> ""
        last.mrrCents == first.mrrCents -> ", no change"
        else -> {
            val by = BigDecimal(abs(last.mrrCents - first.mrrCents) * 100).divide(BigDecimal(first.mrrCents), 1, RoundingMode.HALF_UP)
            ", ${if (last.mrrCents > first.mrrCents) "up" else "down"} ${say.decimal(by, 0, 1)}%"
        }
    }
    return MrrChart.View(
        label = "MRR",
        series = listOf("MRR"),
        stacked = false,
        months = points.map { (date, p) ->
            val how = if (p.verified) "verified" else "self-reported"
            MrrChart.Month(say.monthShort(date), "${say.month(date)}, ${say.money(p.mrrCents)}, $how", listOf(p.mrrCents), faded = !p.verified)
        },
        summary = "From ${say.money(first.mrrCents)} in ${say.month(firstMonth)} to ${say.money(last.mrrCents)} in ${say.month(lastMonth)}$change.",
    )
}

/** New and expansion MRR above the baseline, contraction and churn below it. Null unless two months say how MRR moved. */
private fun movementView(all: Points, say: Say): MrrChart.View? {
    fun ListingDetail.MrrPoint.moves() = listOf(newMrrCents, expansionMrrCents, contractionMrrCents, churnedMrrCents)
    val points = all.filter { (_, p) -> p.moves().any { it != null } }
    if (points.size < 2) return null
    val series = listOf("New", "Expansion", "Contraction", "Churned")
    val totals = series.indices.map { i -> say.money(points.sumOf { (_, p) -> p.moves()[i] ?: 0 }) }
    return MrrChart.View(
        label = "MRR movement",
        series = series,
        stacked = true,
        months = points.map { (date, p) ->
            val words = p.moves().mapIndexed { i, value ->
                "${series[i].lowercase()} " + if (value == null) "n/a" else (if (i < 2) "+" else "-") + say.money(value)
            }
            MrrChart.Month(
                say.monthShort(date), "${say.month(date)}: ${words.joinToString(", ")}",
                p.moves().mapIndexed { i, value -> if (i < 2) value else value?.let { -it } },
            )
        },
        summary = "Over ${points.size} months: ${totals[0]} new, ${totals[1]} expansion, ${totals[2]} contraction and ${totals[3]} churned MRR.",
    )
}

/** Each month's revenue, the seller's stated monthly costs, and the profit left. Null without stated costs or any revenue. */
private fun profitView(points: Points, costs: Long?, say: Say): MrrChart.View? {
    if (costs == null || points.none { (_, p) -> p.revenueCents > 0 }) return null
    val (firstMonth, first) = points.first()
    val (lastMonth, last) = points.last()
    return MrrChart.View(
        label = "Revenue, costs and profit",
        series = listOf("Revenue", "Costs", "Profit"),
        stacked = false,
        months = points.map { (date, p) ->
            val profit = p.revenueCents - costs
            MrrChart.Month(
                say.monthShort(date),
                "${say.month(date)}: revenue ${say.money(p.revenueCents)}, costs ${say.money(costs)}, profit ${say.money(profit)}",
                listOf(p.revenueCents, costs, profit),
            )
        },
        summary = "Revenue went from ${say.money(first.revenueCents)} in ${say.month(firstMonth)} to ${say.money(last.revenueCents)} in " +
            "${say.month(lastMonth)}. Costs are ${say.money(costs)} a month, leaving ${say.money(last.revenueCents - costs)} profit in " +
            "${say.month(lastMonth)}.",
        note = "Costs are the seller's stated monthly running costs, the same every month.",
    )
}

private fun verifiedMonths(points: Points, say: Say): String {
    if (points.all { (_, p) -> p.verified }) return "Every month is verified by the connected source."
    if (points.none { (_, p) -> p.verified }) return "Every month is self-reported."
    // Runs of verified months next to each other.
    val runs = mutableListOf<MutableList<LocalDate>>()
    points.forEachIndexed { index, (date, p) ->
        if (!p.verified) return@forEachIndexed
        if (index > 0 && points[index - 1].second.verified) runs.last() += date else runs += mutableListOf(date)
    }
    val named = runs.map { if (it.size == 1) say.month(it[0]) else "${say.month(it.first())} to ${say.month(it.last())}" }
    return "Verified by the connected source: ${andList(named)}. The other months are self-reported, and drawn lighter."
}

/** "a", "a and b", "a, b, and c". */
internal fun andList(items: List<String>): String = when (items.size) {
    0, 1 -> items.joinToString("")
    2 -> items.joinToString(" and ")
    else -> items.dropLast(1).joinToString(", ") + ", and " + items.last()
}

private fun caveat(c: ListingDetail.Caveat): String? {
    val source = sourceName(c.source) ?: return null
    val texts = c.codes.mapNotNull {
        when (it) {
            "rebuilt_from_current_subscriptions" ->
                "MRR is rebuilt from subscriptions as they are now, so past plan changes are not reflected in earlier months."
            "discounts_not_subtracted" -> "Discounts are not subtracted, so MRR may be higher than what customers actually paid."
            "current_variant_prices" -> "MRR uses each plan variant's current price, not the price at the time."
            else -> null
        }
    } + c.note
    return texts.filter { it.isNotEmpty() }.joinToString(" ").ifEmpty { null }?.let { "$source: $it" }
}
