package com.productexit.app.feature.pages

import com.productexit.app.core.formatMoney
import com.productexit.app.core.net.Access
import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.InstantSerializer
import com.productexit.app.core.net.WireEnum
import com.productexit.app.core.net.WireEnumSerializer
import com.productexit.app.core.net.segment
import com.productexit.app.model.Category
import java.net.URI
import java.net.URISyntaxException
import java.time.Instant
import java.time.ZoneId
import java.util.Locale
import kotlinx.serialization.Serializable

/** Someone's public profile. Never an email address or a background check report. */
@Serializable
data class PublicProfile(
    val id: String,
    private val displayName: String = "",
    private val firstName: String = "",
    private val lastName: String = "",
    val headline: String = "",
    val about: String = "",
    val expertise: List<String> = emptyList(),
    /** Empty when there is no photo. */
    val avatarUrl: String = "",
    val backgroundClear: Boolean = false,
    val identityVerified: Boolean = false,
    @Serializable(with = InstantSerializer::class) val memberSince: Instant,
    /** Null when they haven't saved a buyer profile. */
    val buyer: PublicBuyer? = null,
    val track: TrackRecord = TrackRecord(),
    /** Up to 50, newest first. */
    val reviews: List<Review> = emptyList(),
) {
    /** Their full name, or the name they show when they gave none. */
    val name: String get() = "$firstName $lastName".trim().ifEmpty { displayName }

    /** "Founder · member since 2024". */
    fun subtitle(zone: ZoneId = ZoneId.systemDefault()): String =
        listOf(headline, "member since ${memberSince.atZone(zone).year}").filter { it.isNotEmpty() }.joinToString(" · ")
}

/** What someone looks for as a buyer. */
@Serializable
data class PublicBuyer(
    val buyerType: BuyerType = BuyerType.Unknown,
    val companyName: String = "",
    val about: String = "",
    private val budgetMinCents: Long? = null,
    private val budgetMaxCents: Long? = null,
    val currency: String = "USD",
    private val categories: List<String> = emptyList(),
    private val businessModels: List<String> = emptyList(),
    private val linkedinUrl: String = "",
    private val websiteUrl: String = "",
    val proofOfFunds: Boolean = false,
    val proofTier: ProofTier = ProofTier.Unknown,
) {
    /** "Fund · Acme Capital". */
    val kindLine: String get() = listOf(buyerType.label, companyName).filter { it.isNotEmpty() }.joinToString(" · ")

    /** "Budget $50,000–$250,000", or null when they gave none. */
    fun budget(locale: Locale = Locale.getDefault()): String? {
        val min = budgetMinCents?.let { formatMoney(it, currency, locale) }
        val max = budgetMaxCents?.let { formatMoney(it, currency, locale) }
        return when {
            min != null && max != null -> "Budget $min–$max"
            min != null -> "Budget from $min"
            max != null -> "Budget up to $max"
            else -> null
        }
    }

    val categoryLabels: List<String>
        get() = categories.map { wire ->
            Category.entries.firstOrNull { it != Category.Unknown && it.wire == wire }?.label ?: words(wire.replace("_and_", " & "))
        }

    /** "Subscription, Seat-based". */
    val businessModelsText: String?
        get() = businessModels.joinToString(", ") {
            when (it) {
                "subscription" -> "Subscription"
                "usage_based" -> "Usage-based"
                "seat_based" -> "Seat-based"
                "one_time" -> "One-time purchase"
                "none" -> "None (free)"
                else -> words(it)
            }
        }.ifEmpty { null }

    /** Null without verified funds. */
    val proofText: String? get() = if (proofOfFunds) proofOfFundsText(proofTier) else null

    /** Their LinkedIn and website, when they are web addresses. */
    val links: List<Pair<String, String>>
        get() = listOf("LinkedIn" to linkedinUrl, "Website" to websiteUrl).filter { (_, url) -> isWebPage(url) }

    private fun words(wire: String) = wire.replace('_', ' ').replaceFirstChar { it.uppercase(Locale.ROOT) }

    private fun isWebPage(url: String): Boolean = try {
        URI(url).let { (it.scheme.equals("https", true) || it.scheme.equals("http", true)) && !it.host.isNullOrEmpty() }
    } catch (_: URISyntaxException) {
        false
    }
}

@Serializable(with = DealRoleSerializer::class)
enum class DealRole(override val wire: String) : WireEnum { Buyer("buyer"), Seller("seller"), Unknown("") }

object DealRoleSerializer : WireEnumSerializer<DealRole>("DealRole", DealRole.entries, DealRole.Unknown)

/** Someone's history on Product Exit. */
@Serializable
data class TrackRecord(
    val dealsAsBuyer: Int = 0,
    val dealsAsSeller: Int = 0,
    /** In US dollars, such as "$100k–$500k". Empty with no deals. */
    private val volumeBand: String = "",
    private val ratingAverage: Double? = null,
    val ratingCount: Int = 0,
    private val medianResponseSeconds: Long? = null,
    val recentDeals: List<Deal> = emptyList(),
) {
    /** @param listingName "a SaaS business in {category}" while its NDA hides the name. */
    @Serializable
    data class Deal(
        val listingName: String,
        val role: DealRole = DealRole.Unknown,
        @Serializable(with = InstantSerializer::class) val completedAt: Instant,
    ) {
        /** "Sold Acme". */
        val line: String get() = "${if (role == DealRole.Seller) "Sold" else "Bought"} $listingName"
    }

    private val average: Double? get() = ratingAverage?.takeIf { ratingCount > 0 }

    val volume: String get() = if (volumeBand.isEmpty()) "None yet" else "$volumeBand total"

    fun rating(locale: Locale = Locale.getDefault()): String = ratingText(average, ratingCount, locale)

    /** How many of five stars to fill, as the website rounds. Null with no reviews. */
    val stars: Int? get() = average?.let { WebNumber.round(it).coerceIn(0, 5).toInt() }

    /** What TalkBack says for the stars. */
    val starsLabel: String? get() = average?.let { "${WebNumber.fixed(it, 1)} out of 5" }

    val responseTime: String get() = medianResponseSeconds?.let { "${responseTime(it)} (median, 90 days)" } ?: "No data yet"
}

/** "under an hour", "about 3 hours", "about 2 days", rounded as the website rounds. */
internal fun responseTime(seconds: Long): String {
    if (seconds < 3600) return "under an hour"
    val hours = (seconds + 1800) / 3600
    if (hours < 24) return "about $hours ${if (hours == 1L) "hour" else "hours"}"
    val days = (hours + 12) / 24
    return "about $days ${if (days == 1L) "day" else "days"}"
}

/** A review of one side of a completed deal by the other. */
@Serializable
data class Review(
    val id: String,
    val reviewerId: String,
    val reviewerName: String = "",
    val reviewerAvatarUrl: String = "",
    private val reviewerRole: DealRole = DealRole.Unknown,
    val revieweeId: String,
    val rating: Int,
    /** Only on reviews of a seller. */
    private val accuracy: Int? = null,
    private val communication: Int? = null,
    /** Only on reviews of a seller. */
    private val handover: Int? = null,
    val body: String = "",
    @Serializable(with = InstantSerializer::class) private val createdAt: Instant,
    /** Null until published. */
    @Serializable(with = InstantSerializer::class) private val publishedAt: Instant? = null,
    val reply: Reply? = null,
    /** Staff took it off the profile. */
    private val hidden: Boolean = false,
    /** "a SaaS business in {category}" while its NDA hides the name. */
    private val listingName: String = "",
) {
    @Serializable
    data class Reply(val body: String, @Serializable(with = InstantSerializer::class) val createdAt: Instant)

    /** Published and not taken down. The server sends no others, and a stray one is never shown. */
    val isShown: Boolean get() = publishedAt != null && !hidden

    /** "Buyer of Acme". */
    val context: String get() = "${if (reviewerRole == DealRole.Seller) "Seller" else "Buyer"} of $listingName"

    val date: Instant get() = publishedAt ?: createdAt

    /** "Listing accuracy 4/5 · Communication 5/5". */
    val scores: String
        get() = listOfNotNull(
            accuracy?.let { "Listing accuracy $it/5" },
            communication?.let { "Communication $it/5" },
            handover?.let { "Handover $it/5" },
        ).joinToString(" · ")
}

@Serializable
data class ReviewPage(val reviews: List<Review>, val nextCursor: String? = null)

/** Profiles need no account. Answering a review needs its reviewee's. */
class ProfilesApi(private val api: ApiClient) {
    @Serializable
    private class ProfileReply(val profile: PublicProfile)

    @Serializable
    private class ReviewReply(val review: Review)

    @Serializable
    private class ReplyBody(val body: String)

    @Serializable
    private class ReportBody(val reason: String)

    suspend fun profile(userId: String): PublicProfile =
        api.get<ProfileReply>("/api/v1/profiles/${segment(userId)}", access = Access.Public).profile

    /** Newest first. [cursor] null for the first page. */
    suspend fun reviews(userId: String, cursor: String?): ReviewPage = api.get(
        "/api/v1/profiles/${segment(userId)}/reviews", listOfNotNull("limit" to "50", cursor?.let { "cursor" to it }), Access.Public,
    )

    suspend fun reply(reviewId: String, body: String): Review =
        api.post<ReplyBody, ReviewReply>("/api/v1/reviews/${segment(reviewId)}/reply", ReplyBody(body)).review

    suspend fun report(reviewId: String, reason: String) =
        api.call("POST", "/api/v1/reviews/${segment(reviewId)}/report", ReportBody(reason))
}
