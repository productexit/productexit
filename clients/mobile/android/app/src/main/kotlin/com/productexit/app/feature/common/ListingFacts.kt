package com.productexit.app.feature.common

import com.productexit.app.core.formatApproxMoney
import com.productexit.app.core.formatMoney
import com.productexit.app.model.AssetType
import com.productexit.app.model.Auction
import com.productexit.app.model.ListingSummary
import com.productexit.app.model.Stage
import java.text.NumberFormat
import java.time.Duration
import java.time.Instant
import java.util.Locale

/** What a listing's card says. Wording follows the web's `listing-card.tsx`. */
class ListingFacts(private val listing: ListingSummary, private val locale: Locale = Locale.getDefault()) {
    /** @param approximate the price in the person's own currency, marked as such. */
    data class Price(val label: String, val amount: String, val approximate: String?)

    /** @param value null when there is none, or the NDA hides it: the app can't tell which. */
    data class Metric(val label: String, val value: String?)

    enum class Badge(val label: String, val tone: Tone) {
        Featured("Featured", Tone.Amber),
        Auction("Auction", Tone.Ink),
        Nda("NDA", Tone.Amber),
        EarlyAccess("Early access", Tone.Amber),
        VerifiedRevenue("Verified revenue", Tone.Good),
        CodeScanned("Code scan passed", Tone.Good),
        UnverifiedDomain("Unverified domain", Tone.Neutral),
    }

    private val isChannel = listing.assetType == AssetType.SocialChannel

    /** "Mobile app · Finance". Nothing for a web app, which is what most listings are. */
    val kind: String =
        listOf(if (listing.assetType == AssetType.WebApp) "" else listing.assetType.label, listing.category.label)
            .filter { it.isNotEmpty() }.joinToString(" · ")

    /** What it is built with. A channel isn't software. */
    val techStack: List<String> = if (isChannel) emptyList() else listing.techStack

    val price: Price = run {
        val auction = listing.auction
        val bid = auction?.currentBidCents
        val (label, cents) = when {
            auction == null -> "Asking price" to listing.askingPriceCents
            bid != null -> "Current bid" to bid
            else -> "Starting bid" to auction.startingBidCents
        }
        val converted = listing.displayPriceCents
        val currency = listing.displayCurrency
        val approximate =
            if (converted != null && !currency.isNullOrEmpty() && currency != listing.currency) formatApproxMoney(converted, currency, locale) else null
        Price(label, money(cents), approximate)
    }

    /** Revenue once there is some, traction before that. A channel's audience and revenue, which is never MRR. */
    val metrics: List<Metric> = run {
        val age = Metric("Age", if (listing.ageMonths < 1) "<1 mo" else "${listing.ageMonths} mo")
        when {
            isChannel -> listOf(
                Metric("Subscribers", listing.channel?.subscribers?.let(::count)),
                Metric("Monthly views", listing.channel?.monthlyViews?.let(::count)),
                Metric("Monthly revenue", listing.channel?.monthlyRevenueCents?.let(::money)),
            )
            listing.stage == Stage.PostRevenue ->
                listOf(Metric("MRR", listing.mrrCents?.let(::money)), Metric("Customers", listing.payingCustomers?.let(::count)), age)
            else -> listing.traction.filter { it.label != "Age" }.distinctBy { it.label }.take(2)
                .map { Metric(it.label, count(it.value)) } + age
        }
    }

    val badges: List<Badge> = buildList {
        if (listing.featured) add(Badge.Featured)
        if (listing.auction != null) add(Badge.Auction)
        if (listing.ndaRequired) add(Badge.Nda)
        if (listing.earlyAccess) add(Badge.EarlyAccess)
        // Checks on software: a channel has none of them, and its revenue is never called verified.
        if (!isChannel) {
            if (listing.revenueVerified) add(Badge.VerifiedRevenue)
            if (listing.codeScanPassed) add(Badge.CodeScanned)
            if (listing.domainUnverified) add(Badge.UnverifiedDomain)
        }
    }

    private fun count(value: Long): String = NumberFormat.getIntegerInstance(locale).format(value)
    private fun money(cents: Long): String = formatMoney(cents, listing.currency, locale)
}

/** "3 bids · 2d 4h left · Reserve met". @param spoken full words, for TalkBack. */
fun auctionStatus(auction: Auction, now: Instant, spoken: Boolean = false, locale: Locale = Locale.getDefault()): String =
    listOfNotNull(
        if (auction.bidCount == 1) "1 bid" else "${NumberFormat.getIntegerInstance(locale).format(auction.bidCount)} bids",
        auction.endsAt?.let { timeLeft(it, now, spoken) },
        if (auction.reserveMet) "Reserve met" else null,
    ).joinToString(if (spoken) ", " else " · ")

/** How long an auction has left, the same on a card and on the listing's page. */
fun timeLeft(end: Instant, now: Instant, spoken: Boolean = false): String {
    val left = Duration.between(now, end)
    val seconds = left.seconds
    if (left.isNegative || left.isZero) return "Ended"
    if (seconds < 60) return if (spoken) "less than a minute left" else "<1m left"
    val days = seconds / 86_400
    val hours = seconds % 86_400 / 3600
    val minutes = seconds % 3600 / 60
    val parts = when {
        days > 0 -> listOf(days to "day", hours to "hour")
        hours > 0 -> listOf(hours to "hour", minutes to "minute")
        else -> listOf(minutes to "minute")
    }
    return parts.joinToString(" ") { (count, unit) ->
        if (spoken) "$count $unit${if (count == 1L) "" else "s"}" else "$count${unit.first()}"
    } + " left"
}
