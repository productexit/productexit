package com.productexit.app.feature.listing

import com.productexit.app.core.formatApproxMoney
import com.productexit.app.core.formatMoney
import com.productexit.app.feature.common.Browser
import com.productexit.app.feature.common.Tone
import com.productexit.app.feature.common.timeLeft
import com.productexit.app.feature.offers.DateWords
import com.productexit.app.feature.offers.OfferSide
import com.productexit.app.model.AssetType
import com.productexit.app.model.ListingChannel
import com.productexit.app.model.Stage
import java.math.BigDecimal
import java.math.RoundingMode
import java.net.URI
import java.text.DecimalFormatSymbols
import java.text.NumberFormat
import java.time.Duration
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.ZoneOffset
import java.time.format.DateTimeFormatter
import java.util.Locale
import kotlin.math.abs
import kotlin.math.max
import kotlin.math.roundToLong

/**
 * What a listing's page says. Follows the website's `listing-page.tsx`, in one column.
 *
 * A section is null when there is nothing to put in it, which is also how a section the NDA hides goes: the server
 * sends it empty, and nothing here decides what an NDA covers.
 */
class ListingContent(
    private val d: ListingDetail,
    now: Instant,
    locale: Locale = Locale.getDefault(),
    zone: ZoneId = ZoneId.systemDefault(),
) {
    private val say = Say(d.currency, now, DateWords(locale, zone))
    private val isChannel = d.assetType == AssetType.SocialChannel
    private val isSeller = d.viewer?.isSeller == true
    private val revenueVerified = d.passed("revenue")

    /** The server says the auction takes bids, whatever this phone's clock says: a late bid may have moved the end on. */
    val isLive: Boolean = d.takesBids

    /** The name, or "A software business in …" while the NDA hides it. */
    val title: String = d.shownName
    val category: String = d.category.label

    /** "Mobile app". Null for a web app, which is what most listings are. */
    val type: String? = d.assetType.takeIf { it != AssetType.WebApp }?.label?.ifEmpty { null }
    val badges: List<Pair<String, Tone>> = buildList {
        if (d.stage != Stage.Unknown) add(d.stage.label to if (d.stage == Stage.PostRevenue) Tone.Brand else Tone.Amber)
        if (d.auction != null) add("Auction" to Tone.Ink)
        if (d.plan == "plus") add("Plus" to Tone.Brand)
        if (d.plan == "premium") add("Premium" to Tone.Brand)
        if (d.nda != null) add("NDA" to Tone.Amber)
        if (d.earlyAccessUntil != null) add("Early access" to Tone.Amber)
        // Checks on software: a channel has none of them, and its revenue is never called verified.
        if (!isChannel) {
            if (revenueVerified) add("Verified revenue" to Tone.Good)
            if (d.passed("code_scan")) add("Code scan passed" to Tone.Good)
            if (d.domainUnverified) add("Unverified domain" to Tone.Neutral)
        }
    }

    /** "Subscription billing · listed 6 days ago." */
    val subtitle: String = run {
        val billing = when (d.billingModel) {
            "subscription" -> "Subscription billing"
            "usage_based" -> "Usage-based billing"
            "seat_based" -> "Seat-based billing"
            "one_time" -> "One-time purchase"
            "none" -> "Free, no billing"
            else -> null
        }.takeIf { !isChannel }
        val listed = "listed ${say.ago(d.publishedAt)}."
        if (billing != null) "$billing · $listed" else listed.replaceFirstChar(Char::uppercase)
    }

    /** The heart and the report, for anyone but the seller. */
    val isOthers: Boolean = !isSeller

    val earlyAccess: String? = d.earlyAccessUntil?.let {
        "Early access. This listing opens to everyone on ${say.dates.dateTime(it)}. " +
            "Until then it's shown to Pro buyers and people the seller shares it with."
    }

    val actions = ActionArea()
    val price = Price()

    val video: Video? = d.video?.let(::video)
    val images: List<ListingDetail.Image> = d.images

    val metrics: MetricsGrid = MetricsGrid()
    val channel: Channel? = d.channel?.takeIf { isChannel }?.let(::Channel)
    val saas: List<SaasFigure> = if (isChannel) emptyList() else d.saasMetrics.mapNotNull(::saasFigure)
    val traffic: Traffic? = d.traffic?.takeIf { it.months.isNotEmpty() }?.let(::Traffic)
    val disclaimer: String =
        if (isChannel) "Figures are provided by the seller. Do your own due diligence."
        else "Figures are provided by the seller. Badges mark what Product Exit has verified. Do your own due diligence."
    val bids: BidHistory? = d.auction?.let(::BidHistory)
    val mrr: MrrChart? = if (isChannel) null else mrrChart(d, say, chartSource())
    val about: About? = if (d.description.isEmpty() && d.saleReason.isEmpty()) null else About()
    val socials: List<Destination> = d.socials.mapNotNull { s -> socialNames[s.platform]?.let { destination(it, s.url) } }
    val links: List<Destination> = d.links.mapNotNull { destination(it.label, it.url) }
    val inclusions: List<String> = d.inclusions
    val tech: Tech? = if (isChannel) null else Tech().takeIf { it.languages.isNotEmpty() || it.services.isNotEmpty() || it.stack.isNotEmpty() }
    val code: Code? = if (isChannel) null else d.tech.code?.let(::Code)
    val terms = Terms()
    val checks: List<Check> = checks()
    val noChecks: String =
        if (isChannel) "We haven't checked the seller's identity or background." else "No checks completed yet. Figures are self-reported."
    val seller = SellerCard()

    /** @param selfReported the seller typed it in: Product Exit hasn't verified it. */
    data class Figure(val label: String, val value: String, val selfReported: Boolean = false)
    data class Video(val title: String, val url: String)

    /** Somebody else's web page. Its [host] is shown before leaving the app. */
    data class Destination(val label: String, val url: String, val host: String)

    // What the visitor can do, decided by the server's state alone.

    sealed interface Offer {
        data class YourDeal(val dealId: String) : Offer
        data object YourListing : Offer

        /** Somebody else's deal is on, or it is over. */
        data class Closed(val text: String) : Offer
        data class Bidding(val minimum: String, val standing: String?) : Offer

        /** Their offer, waiting for an answer. */
        data class Pending(val offerId: String, val text: String, val theirMove: Boolean) : Offer
        data object Open : Offer
    }

    inner class ActionArea {
        val nda: NdaNotice? = d.nda?.let(::NdaNotice)
        val offer: Offer = offer()

        /** What a buyer must have before offering or bidding. Empty for the seller. */
        val requirements: List<String> = if (isSeller) emptyList() else requirementTexts(d.buyerRequirements)

        private fun offer(): Offer {
            d.viewer?.dealId?.let { return Offer.YourDeal(it) }
            if (isSeller) return Offer.YourListing
            d.auction?.let { auction ->
                return when {
                    d.takesBids -> Offer.Bidding(
                        minimum = "Minimum bid ${say.money(auction.minNextBidCents)}",
                        standing = when (auction.viewerStatus) {
                            BidStanding.Leading -> "You're the highest bidder."
                            BidStanding.Outbid -> "You've been outbid."
                            BidStanding.None, BidStanding.Unknown -> null
                        },
                    )
                    d.status == ListingStatus.UnderOffer -> Offer.Closed("Auction won. A deal is in progress.")
                    auction.viewerStatus == BidStanding.Leading -> Offer.Closed("This auction has ended. Your bid was the highest.")
                    else -> Offer.Closed("This auction has ended.")
                }
            }
            when (d.status) {
                ListingStatus.Published -> Unit
                ListingStatus.UnderOffer ->
                    return Offer.Closed(if (d.underLoi) "Under LOI. The seller is in exclusive talks." else "Under offer. A deal is in progress.")
                else -> return Offer.Closed("This listing isn't taking offers.")
            }
            val pending = d.viewer?.pendingOffer ?: return Offer.Open
            val amount = say.money(pending.amountCents)
            return Offer.Pending(
                pending.id,
                when (pending.awaiting) {
                    OfferSide.Seller -> "Your offer of $amount is with the seller."
                    OfferSide.Buyer -> "The seller replied with $amount. It's your turn to answer."
                    OfferSide.Unknown -> "You have an open offer of $amount."
                },
                theirMove = pending.awaiting == OfferSide.Buyer,
            )
        }
    }

    enum class NdaAction(val title: String) {
        Sign("Review and sign the NDA"),
        SignIn("Sign in to sign the NDA"),

        /** On the website, in Studio. */
        ReviewSigned("Review signed NDAs"),
    }

    /** What the NDA keeps from this visitor. */
    inner class NdaNotice(nda: ListingDetail.Nda) {
        val unlocked = nda.unlocked
        val hidden: List<String> = nda.hidden.mapNotNull {
            when (it) {
                NdaSection.Identity -> "Product name, logo and links"
                NdaSection.Seller -> "Seller's name and profile"
                NdaSection.Description -> "Description and reason for selling"
                NdaSection.Financials -> "Revenue and costs"
                NdaSection.Traction -> "Traction numbers"
                NdaSection.Media -> "Photos and video"
                NdaSection.Tech -> "Tech stack and infrastructure"
                NdaSection.Unknown -> null
            }
        }
        val title: String = when {
            isSeller -> "NDA required"
            nda.unlocked -> "Confidential details"
            else -> "Some details are confidential"
        }
        val message: String = when {
            isSeller -> "You see everything. Other visitors don't see these until you approve their signed NDA:"
            nda.unlocked -> "You're seeing confidential details covered by the NDA you signed. Keep them to yourself."
            else -> "The seller shares these after you sign ${if (nda.kind == NdaKind.Custom) "their" else "an"} NDA and they approve your request:"
        }

        /** Where their request stands. */
        val standing: String? = when {
            isSeller || nda.unlocked -> null
            nda.status == NdaStatus.Pending -> "You signed the NDA and we emailed you a copy. ${d.seller.displayName} is reviewing your request."
            nda.status == NdaStatus.Declined -> "The seller decided not to share these details with you."
            else -> null
        }
        val action: NdaAction? = when {
            isSeller -> NdaAction.ReviewSigned
            // The server refuses a signature once the listing has ended, and an unknown status may be one it refuses.
            d.status != ListingStatus.Published && d.status != ListingStatus.UnderOffer -> null
            nda.unlocked -> null
            d.viewer == null -> NdaAction.SignIn
            nda.status == NdaStatus.None -> NdaAction.Sign
            else -> null
        }
        val hasSignedCopy: Boolean =
            d.viewer != null && !isSeller && nda.status in setOf(NdaStatus.Pending, NdaStatus.Approved, NdaStatus.Declined)
    }

    // Price

    inner class Price {
        private val auction = d.auction

        /** The bidding card shows the only countdown while bids are open. */
        private val showsClock = actions.offer !is Offer.Bidding
        private val cents = auction?.let { it.currentBidCents ?: it.startingBidCents } ?: d.askingPriceCents
        val label: String = if (auction == null) "Asking price" else if (auction.currentBidCents == null) "Starting bid" else "Current bid"
        val amount: String = say.money(cents)

        /** "≈ €59,000", only when the visitor's currency is another. */
        val approximate: String? = d.displayPriceCents?.let { shown ->
            d.displayCurrency?.takeIf { it.isNotEmpty() && it != d.currency }?.let { formatApproxMoney(shown, it, say.locale) }
        }

        /** "≈ 2.5× annualized revenue". */
        val multiple: String? = d.metrics.mrrCents?.takeIf { it > 0 && !isChannel }?.let {
            val times = BigDecimal(cents).divide(BigDecimal(it * 12), 1, RoundingMode.HALF_UP)
            "≈ ${say.decimal(times, 1, 1)}× annualized revenue"
        }

        /** "Ends December 23, 2026 at 9:24 AM", beside the countdown while the auction runs. */
        fun ends(now: Instant): String? =
            auction?.endsAt?.takeIf { showsClock && auction.open && it > now }?.let { "Ends ${say.dates.dateTime(it)}" }

        /** "3 bids · 2d 4h left · Reserve not met". Null when it isn't an auction. */
        fun auctionStatus(now: Instant, spoken: Boolean = false): String? = auction?.let {
            listOfNotNull(
                if (it.bidCount == 1) "1 bid" else "${say.count(it.bidCount)} bids",
                it.endsAt?.takeIf { showsClock }?.let { end -> timeLeft(end, now, spoken) },
                if (it.reserveMet) "Reserve met" else "Reserve not met",
            ).joinToString(if (spoken) ", " else " · ")
        }
    }

    private fun video(video: ListingDetail.Video): Video? {
        // Only the three providers the server accepts, on their own sites.
        val (name, hosts) = when (video.provider) {
            "youtube" -> "YouTube" to listOf("youtube.com", "youtu.be", "youtube-nocookie.com")
            "vimeo" -> "Vimeo" to listOf("vimeo.com")
            "loom" -> "Loom" to listOf("loom.com")
            else -> return null
        }
        return if (Browser.isOn(video.url, hosts)) Video("Watch on $name", video.url) else null
    }

    // Figures

    inner class MetricsGrid {
        val figures: List<Figure> = buildList {
            val m = d.metrics
            fun add(label: String, value: String?, selfReported: Boolean) {
                if (value != null) add(Figure(label, value, selfReported))
            }
            if (isChannel) {
                // The seller's own figures, reviewed or not: a review is a check on one date.
                add("Subscribers", d.channel?.subscribers?.let(say::count), true)
                add("Monthly views", d.channel?.monthlyViews?.let(say::count), true)
                add("Monthly revenue", d.channel?.monthlyRevenueCents?.let(say::money), true)
                add("Monthly profit", d.channel?.monthlyProfitCents?.let(say::money), true)
            } else {
                if (d.stage == Stage.PostRevenue) {
                    add("Monthly recurring revenue", m.mrrCents?.let(say::money), !revenueVerified)
                    add("Trailing 12-mo revenue", m.trailingRevenueCents?.let(say::money), !revenueVerified)
                    add("Paying customers", m.payingCustomers?.let(say::count), !revenueVerified)
                    add("Monthly churn", m.churnBps?.let(say::percent), !revenueVerified)
                } else {
                    d.traction.distinctBy { it.label }.forEach { add(it.label, say.count(it.value), true) }
                }
                add("Monthly costs", m.monthlyCostsCents?.let(say::money), true)
                add("Net revenue retention", m.nrrBps?.let(say::percent), !revenueVerified)
            }
            add("Age", "${d.ageMonths} mo", false)
        }

        /** "Verified by Stripe · last synced 2 h ago", or "Verified by Stripe until December 1, 2026". */
        val verifiedBy: Source? = sourceName(d.metrics.revenueSource)?.takeIf { !isChannel && d.stage == Stage.PostRevenue }?.let { name ->
            val until = d.metrics.revenueVerifiedUntil
            when {
                revenueVerified -> Source("Verified by $name" + d.metrics.revenueSyncedAt?.let { " · last synced ${say.ago(it)}" }.orEmpty(), true)
                until != null -> Source("Verified by $name until ${say.dates.long(until)}", false)
                else -> null
            }
        }
    }

    /** @param isCurrent the connector is still connected. */
    data class Source(val text: String, val isCurrent: Boolean)

    /** @param definition how it is worked out, the same on every listing. */
    data class SaasFigure(val label: String, val definition: String, val value: String, val source: String, val sourceHelp: String)

    private fun saasFigure(m: ListingDetail.SaasMetric): SaasFigure? {
        val (label, definition) = saasDefinitions[m.key] ?: return null
        val (source, help) = when (m.source) {
            "verified" -> "Verified" to "Computed from the connected payment source."
            "self_reported" -> "Self-reported" to "Entered by the seller."
            "partial" -> "Partial" to "Mixes connected data with figures the seller entered, such as costs."
            else -> "" to ""
        }
        val value = when {
            m.na -> "n/a"
            m.unit == "bps" -> say.percent(m.value)
            m.unit == "cents" -> say.money(m.value)
            else -> say.count(m.value)
        }
        return SaasFigure(label, definition, value, source, help)
    }

    inner class Traffic(t: ListingDetail.Traffic) {
        /** @param share of the busiest month shown, for the bar. */
        inner class Month(val label: String, val visitors: String, val pageviews: String, val share: Float)

        private val name = if (t.source == "plausible") "Plausible" else "the connected source"
        val verifiedBy: Source =
            if (t.verifiedUntil != null) Source("Verified by $name until ${say.dates.long(t.verifiedUntil)}", false)
            else Source("Verified by $name" + t.syncedAt?.let { " · synced ${say.ago(it)}" }.orEmpty(), true)
        private val shown = t.months.reversed().take(12)

        /** The newest month is still going. */
        private val partial = t.verifiedUntil == null
        val facts: List<Figure> = buildList {
            shown.getOrNull(if (partial) 1 else 0)?.let {
                val month = say.month(it.period.atZone(ZoneOffset.UTC).toLocalDate())
                add(Figure("Visitors, $month", say.count(it.visitors)))
                add(Figure("Pageviews, $month", say.count(it.pageviews)))
            }
            add(Figure("Visitors, last ${shown.size} months", say.count(shown.sumOf { it.visitors })))
        }

        /** Newest first, up to 12. */
        val months: List<Month> = shown.mapIndexed { index, m ->
            Month(
                say.month(m.period.atZone(ZoneOffset.UTC).toLocalDate()) + if (partial && index == 0) " (so far)" else "",
                say.count(m.visitors),
                say.count(m.pageviews),
                m.visitors.toFloat() / max(1, shown.maxOf { it.visitors }),
            )
        }
    }

    inner class BidHistory(a: ListingDetail.AuctionDetail) {
        /** @param bidder "You", or an alias such as "Bidder 2". */
        inner class Row(val bidder: String, val whenPlaced: String, val amount: String)

        val rows: List<Row> = a.bids.map { Row(if (it.isViewer) "You" else it.alias, say.ago(it.createdAt), say.money(it.amountCents)) }
        val empty: String = "No bids yet. The starting bid is ${say.money(a.startingBidCents)}."
    }

    private fun chartSource(): Source {
        val m = d.metrics
        val name = sourceName(m.revenueSource)
        return when {
            name != null && m.revenueVerifiedUntil != null -> Source("Verified by $name until ${say.dates.long(m.revenueVerifiedUntil)}", false)
            name != null && m.revenueSyncedAt != null -> Source("Verified by $name · synced ${say.ago(m.revenueSyncedAt)}", true)
            else -> Source("Self-reported", false)
        }
    }

    // A YouTube channel

    inner class Channel(c: ListingChannel) {
        val link: Destination? = c.channelUrl?.takeIf { Browser.isOn(it, listOf("youtube.com")) }?.let { destination("Open the channel on YouTube", it) }
        val facts: List<Figure> = listOf(
            Figure("Niche", c.niche.ifEmpty { "—" }),
            Figure("Monetization", if (c.monetized) "In the YouTube Partner Program" else "Not monetized by YouTube"),
            Figure("Active strikes", if (c.activeStrikes == 0) "None" else say.count(c.activeStrikes)),
            Figure("Brand Account", if (c.brandAccount) "Yes" else "No"),
        )

        /** Staff looked at the seller's exports once: less than the connected revenue other listings can have. */
        val review: String? = c.revenueReviewedAt?.let { "Revenue reviewed by our team on ${say.dates.long(it)}" }
        val reviewExplained = "We checked the revenue exports the seller gave us on that date. It isn't a guarantee, and we don't " +
            "follow the channel's revenue after it. Ask to see current figures before you buy."
        val contentNotes: String? = c.contentNotes?.trim()?.ifEmpty { null }
        val transfer: String =
            (if (c.brandAccount) "" else "This channel isn't on a Brand Account yet, so the seller has to move it to one first. ") +
                "The channel changes hands when the seller makes you the primary owner of its Brand Account. " +
                "Google makes a new owner wait 7 days before they can become the primary owner. " +
                "The seller's AdSense account doesn't transfer: you link your own."
    }

    // What is for sale

    inner class About {
        val title = if (isChannel) "About the channel" else "About the product"
        val description: String = d.description
        val saleReason: String = d.saleReason

        /** The first six sentences, when there are more. */
        val preview: String? = firstSentences(d.description, 6)

        /** "Read all (2 min)". */
        val readAll: String? = preview?.let {
            val words = d.description.split(Regex("\\s+")).count(String::isNotEmpty)
            "Read all (${max(1, (words / 200.0).roundToLong())} min)"
        }
    }

    inner class Tech {
        inner class Language(val name: String, val share: String, val fraction: Float)
        inner class Service(val layer: String, val service: String, val transfersAs: String, val cost: String)

        private val t = d.tech

        /** "3,970 commits · 52% test coverage · code scan passed". */
        val summary: String? = listOfNotNull(
            t.commitCount?.let { "${say.count(it)} commits" },
            t.testCoverageBps?.let { "${say.percent(it)} test coverage" },
            if (t.codeScanPassed) "code scan passed" else null,
        ).joinToString(" · ").ifEmpty { null }
        val stack: List<String> = d.techStack

        /** The three biggest, then "Other". */
        val languages: List<Language> = run {
            val other = t.languages.drop(3).sumOf { it.shareBps }
            (t.languages.take(3) + listOfNotNull(ListingDetail.Language("Other", other).takeIf { other > 0 }))
                .map { Language(it.name, say.percent(it.shareBps), it.shareBps / 10_000f) }
        }
        val services: List<Service> = t.services.map {
            Service(it.layer, it.service, it.transfersAs, it.monthlyCostCents?.let(say::money) ?: it.costNote.ifEmpty { "—" })
        }
    }

    inner class Code(c: ListingDetail.Code) {
        val verified = c.verified
        val facts: List<Figure> = listOf(
            Figure("Commits, last 30 days", say.count(c.commits30d)),
            Figure("Commits, last 90 days", say.count(c.commits90d)),
            Figure("Last commit", c.lastCommitAt?.let(say.dates::long) ?: "—"),
            Figure("Contributors", say.count(c.contributors)),
            Figure(
                "Repository age",
                when {
                    c.repoAgeMonths < 1 -> "Under a month"
                    c.repoAgeMonths < 24 -> "${c.repoAgeMonths} ${if (c.repoAgeMonths == 1) "month" else "months"}"
                    else -> "${say.decimal(BigDecimal(c.repoAgeMonths).divide(BigDecimal(12), 1, RoundingMode.HALF_UP), 0, 1)} years"
                },
            ),
            Figure("Open issues", say.count(c.openIssues)),
            Figure("Lines of code (approx.)", "~${say.count(c.approxLines)}"),
            Figure("CI configured", if (c.ciConfigured) "Yes" else "No"),
        )

        /** "Go 67% · TypeScript 33%". */
        val languages: String? = c.languages.take(4).joinToString(" · ") { "${it.name} ${say.percent(it.shareBps)}" }.ifEmpty { null }
        val repositories: String? = c.repoNames.joinToString(", ").ifEmpty { null }
        val note = "Read-only statistics. The source code itself is never shared through Product Exit."
    }

    // Terms, checks and the seller

    inner class Terms {
        val escrow = "Your payment is held in escrow. It's released to the seller only after every handover item is confirmed " +
            "and your ${d.inspectionDays}-day inspection window ends."
        val handover: String? = listOfNotNull(
            d.supportDays?.let { if (it == 0) "no post-sale support" else "$it days of support" },
            d.nonCompeteMonths?.let { if (it == 0) "no non-compete" else "a $it-month non-compete" },
        ).joinToString(" and ").ifEmpty { null }
            ?.let { "Handover contract: $it. You and the seller both sign it when an offer is accepted." }
    }

    data class Check(val title: String, val detail: String)

    private fun checks(): List<Check> = buildList {
        d.verifications.filter { it.status == "passed" }.forEach {
            when (it.kind) {
                // A channel's revenue review isn't one of these: the channel's own section says what it was.
                "revenue" -> if (!isChannel) add(Check("Revenue verified", it.detail))
                "code_scan" -> add(Check("Code scan passed", it.detail))
                "domain" -> add(Check("Domain ownership confirmed", it.detail))
                "traffic" -> add(Check("Traffic verified", it.detail))
            }
        }
        if (d.seller.backgroundClear) add(Check("Background check clear", "Checked with Checkr"))
        if (d.seller.identityVerified) add(Check("Seller identity verified", "Government ID and selfie, checked with Stripe Identity"))
    }

    inner class SellerCard {
        private val s = d.seller
        val id = s.id
        val name = s.displayName

        /** False while the NDA hides who they are: there is no profile to open. */
        val opensProfile = !s.nameHidden
        val avatarUrl = s.avatarUrl

        /** "Backend engineer · member since 2026". */
        val subtitle: String = listOf(s.headline, "member since ${s.memberSince.atZone(say.dates.zone).year}").filter { it.isNotEmpty() }.joinToString(" · ")

        /** "4.5 (3 reviews)". Rounded as the website's `toFixed(1)`: 4.25 is 4.3. */
        val rating: String = if (s.nameHidden) "Name and reviews are shared once the seller approves your NDA." else if (s.ratingAverage == null || s.ratingCount <= 0) "No reviews yet" else
            "${say.decimal(BigDecimal(s.ratingAverage), 1, 1)} (${say.count(s.ratingCount)} ${if (s.ratingCount == 1) "review" else "reviews"})"
        val identityVerified = s.identityVerified
        val backgroundClear = s.backgroundClear
        val facts: List<Figure> = listOfNotNull(
            Figure("Products sold", say.count(s.productsSold)),
            d.supportDays?.let { Figure("Post-sale support", "$it days") },
            d.nonCompeteMonths?.let { Figure("Non-compete", if (it == 0) "None" else "$it months") },
        )
    }
}

/** Open on the server and published. */
val ListingDetail.takesBids: Boolean get() = auction?.open == true && status == ListingStatus.Published

/** The listing's name as this person may see it. */
val ListingDetail.shownName: String
    get() {
        val hidden = nda != null && !nda.unlocked && NdaSection.Identity in nda.hidden
        return when {
            !hidden -> name
            assetType == AssetType.SocialChannel -> "A YouTube channel in ${category.label.lowercase()}"
            else -> "A software business in ${category.label.lowercase()}"
        }
    }

private fun ListingDetail.passed(kind: String) = verifications.any { it.kind == kind && it.status == "passed" }

/** What the seller asks of buyers before an NDA, an offer or a bid. It doesn't say whether this buyer has it. */
fun requirementTexts(r: ListingDetail.BuyerRequirements): List<String> = listOfNotNull(
    if (r.requireIdentity) "Verified identity" else null,
    if (!r.requireProofOfFunds) null else when (r.proofTier) {
        "under_50k" -> "Under \$50k"
        "50k_250k" -> "\$50k–\$250k"
        "250k_1m" -> "\$250k–\$1m"
        "1m_plus" -> "\$1m+"
        else -> null
    }.let { if (it == null) "Proof of funds" else "Proof of funds ($it or above)" },
)

/** Web pages only, so a seller's link can't open something else on the phone. */
internal fun destination(label: String, url: String): ListingContent.Destination? {
    val uri = runCatching { URI(url) }.getOrNull() ?: return null
    val host = uri.host?.ifEmpty { null } ?: return null
    return if (uri.scheme?.lowercase() in setOf("https", "http")) ListingContent.Destination(label, url, host) else null
}

/** Cut after [count] sentences. Null when it already fits. */
internal fun firstSentences(text: String, count: Int): String? {
    var seen = 0
    text.forEachIndexed { index, c ->
        if (c in ".!?" && (index == text.lastIndex || text[index + 1].isWhitespace()) && ++seen == count) {
            return if (text.substring(index + 1).isBlank()) null else text.substring(0, index + 1)
        }
    }
    return null
}

internal fun sourceName(source: String): String? = when (source) {
    "stripe" -> "Stripe"
    "paddle" -> "Paddle"
    "lemon_squeezy" -> "Lemon Squeezy"
    "dodo_payments" -> "Dodo Payments"
    else -> null
}

private val socialNames = mapOf(
    "github" to "GitHub", "x" to "X", "instagram" to "Instagram", "facebook" to "Facebook", "tiktok" to "TikTok", "youtube" to "YouTube",
)

/** The website's `metric-labels.ts`. */
private val saasDefinitions = mapOf(
    "growth_3m" to ("MRR growth, 3 months" to "Compounded monthly MRR growth over the last 3 months."),
    "growth_6m" to ("MRR growth, 6 months" to "Compounded monthly MRR growth over the last 6 months."),
    "growth_12m" to ("MRR growth, 12 months" to "Compounded monthly MRR growth over the last 12 months."),
    "gross_churn" to ("Gross MRR churn" to "Churned plus contraction MRR divided by starting MRR. Monthly, averaged over the last 3 months."),
    "nrr" to ("Net revenue retention" to "Starting MRR plus expansion and reactivation, minus contraction and churned MRR, divided by starting MRR. Annualised from the last 3 months."),
    "logo_churn" to ("Logo churn" to "Customers lost divided by customers at the start of the month. Monthly, averaged over the last 3 months."),
    "arpu" to ("ARPU" to "Average revenue per user: MRR divided by paying customers."),
    "ltv" to ("LTV" to "Lifetime value: ARPU times gross margin, divided by monthly logo churn. Not available when churn is zero."),
    "cac" to ("CAC" to "Customer acquisition cost: marketing spend divided by new customers over the last 3 months. Always self-reported."),
    "annual_profit" to ("Annual profit" to "Trailing 12-month revenue minus 12 months of the stated running costs."),
    "profit_margin" to ("Profit margin" to "Annual profit divided by trailing 12-month revenue."),
    "top_customer" to ("Largest customer" to "The largest customer's share of MRR."),
    "top10_customers" to ("Top 10 customers" to "The ten largest customers' share of MRR."),
)

/** How the page writes numbers, money and dates. */
internal class Say(val currency: String, private val now: Instant, val dates: DateWords) {
    val locale: Locale get() = dates.locale

    fun money(cents: Long): String = formatMoney(cents, currency, locale)
    fun count(value: Number): String = NumberFormat.getIntegerInstance(locale).format(value.toLong())

    fun decimal(value: BigDecimal, min: Int, max: Int): String = NumberFormat.getNumberInstance(locale).apply {
        minimumFractionDigits = min
        maximumFractionDigits = max
        roundingMode = RoundingMode.HALF_UP
    }.format(value)

    /** Basis points as a percentage, to one decimal at most, as the website's `percentFromBps`. */
    fun percent(bps: Number): String = "${decimal(BigDecimal.valueOf(bps.toLong(), 2), 0, 1)}%"

    /** "January 2026". Months are whole months in UTC on the server. */
    fun month(date: LocalDate): String = DateTimeFormatter.ofPattern("MMMM yyyy", locale).format(date)
    fun monthShort(date: LocalDate): String = DateTimeFormatter.ofPattern("MMM", locale).format(date)

    /** "just now", "5 min ago", "3 h ago", "6 days ago". */
    fun ago(date: Instant): String {
        val minutes = max(0, (Duration.between(date, now).seconds / 60.0).roundToLong())
        val hours = (minutes / 60.0).roundToLong()
        val days = (hours / 24.0).roundToLong()
        return when {
            minutes < 1 -> "just now"
            minutes < 60 -> "$minutes min ago"
            hours < 24 -> "$hours h ago"
            else -> "$days ${if (days == 1L) "day" else "days"} ago"
        }
    }

    /** A short amount for a chart's axis: "$4K". At most three figures. */
    fun axis(cents: Long): String {
        val digits = runCatching { java.util.Currency.getInstance(currency).defaultFractionDigits }.getOrDefault(2).coerceAtLeast(0)
        var amount = BigDecimal.valueOf(abs(cents), digits)
        var suffix = ""
        for (next in listOf("K", "M", "B", "T")) {
            if (amount < BigDecimal(1000)) break
            amount = amount.movePointLeft(3)
            suffix = next
        }
        val rounded = amount.round(java.math.MathContext(3, RoundingMode.HALF_UP))
        val whole = rounded.toBigInteger().toString()
        val fraction = rounded.stripTrailingZeros().toPlainString().substringAfter('.', "")
        val number = if (fraction.isEmpty()) whole else whole + DecimalFormatSymbols.getInstance(locale).decimalSeparator + fraction
        // The symbol goes where the language puts it, so the number is put into a formatted zero.
        return (if (cents < 0) "-" else "") + money(0).replaceFirst("0", number + suffix)
    }
}
