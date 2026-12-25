package com.productexit.app.feature.offers

import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.ErrorCode
import com.productexit.app.core.net.InstantSerializer
import com.productexit.app.core.net.WireEnum
import com.productexit.app.core.net.WireEnumSerializer
import com.productexit.app.core.net.code
import com.productexit.app.core.net.segment
import com.productexit.app.feature.common.userMessage
import com.productexit.app.model.AssetType
import java.time.Instant
import kotlinx.serialization.Serializable

@Serializable(with = OfferSideSerializer::class)
enum class OfferSide(override val wire: String) : WireEnum { Buyer("buyer"), Seller("seller"), Unknown("") }

@Serializable(with = OfferStatusSerializer::class)
enum class OfferStatus(override val wire: String) : WireEnum {
    Pending("pending"),
    Accepted("accepted"),
    Declined("declined"),
    Withdrawn("withdrawn"),
    Countered("countered"),
    Expired("expired"),
    Unknown(""),
}

/** How a business changes hands: its assets, or the company itself. */
@Serializable(with = SaleTypeSerializer::class)
enum class SaleType(override val wire: String) : WireEnum { Asset("asset"), Share("share"), Unknown("") }

object OfferSideSerializer : WireEnumSerializer<OfferSide>("OfferSide", OfferSide.entries, OfferSide.Unknown)
object OfferStatusSerializer : WireEnumSerializer<OfferStatus>("OfferStatus", OfferStatus.entries, OfferStatus.Unknown)
object SaleTypeSerializer : WireEnumSerializer<SaleType>("SaleType", SaleType.entries, SaleType.Unknown)

/** One negotiation: the fields of its latest proposal, and every proposal, oldest first. */
@Serializable
data class OfferThread(
    /** The latest proposal: act on this one. */
    val id: String,
    val threadId: String,
    val listingId: String,
    val assetType: AssetType = AssetType.Unknown,
    /** The name, or what the NDA lets them see of it. */
    val productName: String,
    val amountCents: Long,
    val currency: String,
    val message: String = "",
    val status: OfferStatus,
    @Serializable(with = InstantSerializer::class) val createdAt: Instant,
    /** Who must answer while it is pending. */
    val awaiting: OfferSide = OfferSide.Unknown,
    @Serializable(with = InstantSerializer::class) val expiresAt: Instant? = null,
    val proposedInspectionDays: Int? = null,
    val proposedSupportDays: Int? = null,
    val termsNote: String = "",
    val dealId: String? = null,
    /** The seller is in exclusive talks with someone else: it stays pending, and its expiry is frozen. */
    @Serializable(with = InstantSerializer::class) val pausedAt: Instant? = null,
    val history: List<OfferStep> = emptyList(),
) {
    /** Whether [offerId] is this negotiation, or any proposal in it. */
    fun has(offerId: String) = threadId == offerId || id == offerId || history.any { it.id == offerId }
}

@Serializable
data class OfferStep(
    val id: String,
    val proposedBy: OfferSide,
    val amountCents: Long,
    val message: String = "",
    val inspectionDays: Int? = null,
    val supportDays: Int? = null,
    val termsNote: String = "",
    @Serializable(with = InstantSerializer::class) val createdAt: Instant,
)

@Serializable
data class MakeOffer(
    val amountCents: Long,
    val message: String,
    /** Always the listing's. */
    val currency: String,
    /** Only a share sale is named: an asset sale is the default. */
    val saleType: SaleType? = null,
)

/** A term left out keeps the listing's own. */
@Serializable
data class Counter(
    val amountCents: Long,
    val message: String,
    val termsNote: String,
    val inspectionDays: Int? = null,
    val supportDays: Int? = null,
    val expiresInDays: Int? = null,
)

class OffersApi(private val api: ApiClient) {
    suspend fun mine(): List<OfferThread> =
        api.get<OfferList>("/api/v1/me/offers").offers.sortedByDescending { it.createdAt }

    suspend fun make(listingId: String, offer: MakeOffer) =
        api.call("POST", "/api/v1/listings/${segment(listingId)}/offers", offer)

    suspend fun counter(offerId: String, counter: Counter) = api.call("POST", "/api/v1/offers/${segment(offerId)}/counter", counter)

    /** Returns the deal that opened. A buyer signs nothing here. */
    suspend fun accept(offerId: String): String =
        api.post<Empty, Accepted>("/api/v1/offers/${segment(offerId)}/accept", Empty()).dealId

    suspend fun decline(offerId: String) = api.call("POST", "/api/v1/offers/${segment(offerId)}/decline")
    suspend fun withdraw(offerId: String) = api.call("POST", "/api/v1/offers/${segment(offerId)}/withdraw")

    /** Until their first offer, an unfinished buyer profile is pointed out on the form. Null when there is nothing to say. */
    suspend fun firstOfferNudge(): String? {
        val profile = api.get<ProfileReply>("/api/v1/me/buyer-profile").profile
        if (profile.offerCount > 0 || profile.completeness >= 100) return null
        return "Your buyer profile is ${profile.completeness}% complete. Finish it so sellers know who you are before your first offer."
    }

    @Serializable private class ProfileReply(val profile: Profile)
    @Serializable private class Profile(val completeness: Int, val offerCount: Int)
    @Serializable private class OfferList(val offers: List<OfferThread>)
    @Serializable private class Accepted(val dealId: String)
    @Serializable private class Empty
}

/** Which part of a form is wrong. In the order the forms show them. */
enum class OfferField { Amount, SaleType, Inspection, Support, Message, TermsNote, Expiry, Acknowledgement, Form }

/** Which field a refusal is about. The server names none, so a validation's own words say. */
fun offerField(error: ApiException): OfferField {
    val text = error.message.orEmpty()
    return when (error.code) {
        "CURRENCY_MISMATCH" -> OfferField.Amount
        "OBJECTIONABLE_CONTENT" -> OfferField.Message
        ErrorCode.CONFLICT -> if (text.startsWith("This seller doesn't accept")) OfferField.SaleType else OfferField.Form
        ErrorCode.VALIDATION_FAILED -> refusalPrefixes.firstOrNull { text.startsWith(it.first) }?.second ?: OfferField.Form
        else -> OfferField.Form
    }
}

private val refusalPrefixes = listOf(
    "Offer must be" to OfferField.Amount,
    "The amount" to OfferField.Amount,
    "Price must be" to OfferField.Amount,
    "Message" to OfferField.Message,
    "Terms note" to OfferField.TermsNote,
    "Choose an asset sale" to OfferField.SaleType,
    "The inspection period" to OfferField.Inspection,
    "Post-sale support" to OfferField.Support,
    "An offer can stay open" to OfferField.Expiry,
)

/** The server's message, except where the app has its own words. */
fun ApiException.offerMessage(): String =
    if (code == ErrorCode.MEMBERSHIP_REQUIRED) "This needs a Pro membership." else userMessage()

/** Something a buyer can do to meet what a seller asks for. */
enum class RequirementAction(val title: String) {
    VerifyIdentity("Verify your identity"),
    AddProofOfFunds("Add proof of funds"),
}

/** Why the server refused an NDA, an offer or a bid, and what would fix it. */
data class Requirements(val message: String, val actions: List<RequirementAction>, val afterwards: String? = null) {
    companion object {
        /** Null for any error but `BUYER_REQUIREMENTS_NOT_MET` and `IDENTITY_REQUIRED`. */
        fun of(error: ApiException): Requirements? = when (error.code) {
            "IDENTITY_REQUIRED" -> Requirements(error.message.orEmpty(), listOf(RequirementAction.VerifyIdentity), "Then try again.")
            "BUYER_REQUIREMENTS_NOT_MET" -> {
                val missing = (error as ApiException.Http).missing
                Requirements(
                    error.message.orEmpty(),
                    // One the app doesn't know is left out, never guessed at.
                    listOfNotNull(
                        RequirementAction.VerifyIdentity.takeIf { "identity" in missing },
                        RequirementAction.AddProofOfFunds.takeIf { "proof_of_funds" in missing },
                    ),
                )
            }
            else -> null
        }
    }
}
