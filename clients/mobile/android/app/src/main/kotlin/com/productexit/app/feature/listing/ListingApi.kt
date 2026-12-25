package com.productexit.app.feature.listing

import com.productexit.app.core.net.Access
import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.HttpReply
import com.productexit.app.core.net.InstantSerializer
import com.productexit.app.core.net.UploadFile
import com.productexit.app.core.net.WireEnum
import com.productexit.app.core.net.WireEnumSerializer
import com.productexit.app.core.net.segment
import com.productexit.app.feature.offers.OfferSide
import com.productexit.app.ui.ListingRef
import java.time.Instant
import java.util.UUID
import kotlinx.serialization.Serializable

/** A listing's own page and what a buyer does on it, but for offers (`OffersApi`). */
class ListingApi(
    private val api: ApiClient,
    /** The currency the person wants to see prices in, or null for each listing's own. */
    private val currency: () -> String? = { null },
    /** What the server converts prices to. It refuses a request naming any other currency. */
    private val supported: suspend () -> List<String> = { emptyList() },
) {
    /**
     * @param counted a visit for the seller's analytics. Only the first load of a page is one: a refresh, or reading it
     *   again after an action, is not.
     */
    suspend fun load(listing: ListingRef, counted: Boolean = false): ListingDetail {
        val shown = currency()?.takeIf { it in supportedCurrencies() }
        return api.get<ListingReply>(
            path(listing.ref),
            buildList {
                listing.share?.let { add("share" to it) }
                shown?.let { add("currency" to it) }
                if (!counted) {
                    add("view" to "0")
                } else {
                    if (listing.openedInApp) add("ref" to "internal")
                    listing.src?.let { add("src" to it) }
                }
            },
            // Browsing needs no account, and a signed-in person sees their own offers and deals on it.
            Access.Public,
        ).listing
    }

    private suspend fun supportedCurrencies(): List<String> = try {
        supported()
    } catch (e: ApiException.Network) {
        throw e // the listing would fail too, after a second timeout
    } catch (_: ApiException) {
        emptyList() // converted prices are a nicety
    }

    suspend fun bid(listingId: String, amountCents: Long, currency: String) =
        api.call("POST", "${path(listingId)}/bids", BidBody(amountCents, currency))

    /** One report per person per listing. */
    suspend fun report(listingId: String, reason: ReportReason, detail: String) =
        api.call("POST", "${path(listingId)}/report", ReportBody(reason, detail))

    /** Every month of the listing's figures. For Pro buyers and the seller. */
    suspend fun metricsCsv(listingId: String): ByteArray = api.send("GET", "${path(listingId)}/metrics.csv").bytes

    // The NDA

    suspend fun nda(listingId: String): NdaAgreement = api.get<AgreementReply>("${path(listingId)}/nda").agreement

    /** The seller's own PDF, for a custom NDA. */
    suspend fun ndaDocument(listingId: String): ByteArray = api.send("GET", "${path(listingId)}/nda/document").bytes
    suspend fun signNda(listingId: String, signature: SignRequest) = api.call("POST", "${path(listingId)}/nda/sign", signature)
    suspend fun esignConsent(): EsignConsent = api.get("/api/v1/esign-consent", access = Access.Public)

    /** The person's own copies of everything they signed. */
    suspend fun signedDocuments(): List<SignedDocument> = api.get<DocumentsReply>("/api/v1/me/signed-documents").documents
    suspend fun signedDocument(id: String): ByteArray = api.send("GET", "/api/v1/signed-documents/${segment(id)}/file").bytes

    // The data room

    suspend fun dataRoom(listingId: String): DataRoom = api.get<RoomReply>("${path(listingId)}/data-room").room

    /** @param folderId null for the whole room. */
    suspend fun ask(listingId: String, question: String, folderId: String?): DataRoom =
        api.post<QuestionBody, RoomReply>("${path(listingId)}/data-room/questions", QuestionBody(question, folderId)).room

    suspend fun closeQuestion(listingId: String, questionId: String): DataRoom =
        api.send("POST", "${path(listingId)}/data-room/questions/${segment(questionId)}/close").decode<RoomReply>().room

    /** @param download to share or save it, which the server refuses from a view-only folder. */
    suspend fun dataRoomFile(fileId: String, download: Boolean): HttpReply =
        api.send("GET", "/api/v1/data-room/files/${segment(fileId)}", if (download) listOf("download" to "1") else emptyList())

    // A question to the seller

    /** Starts a conversation about the listing, or adds to the one there is. Returns its id. */
    suspend fun message(listingId: String, body: String, files: List<UploadFile>): String =
        api.upload("${path(listingId)}/conversations", "files", files, mapOf("body" to body)).decode<SentMessage>().conversationId

    /** This buyer's conversation about the listing, if there is one. */
    suspend fun conversation(listingId: String): String? =
        api.get<ConversationsReply>("/api/v1/me/conversations").conversations
            .firstOrNull { it.role == OfferSide.Buyer && it.listingId.equals(listingId, ignoreCase = true) }?.id

    private fun path(listing: String) = "/api/v1/listings/${segment(listing)}"

    @Serializable private class ListingReply(val listing: ListingDetail)
    @Serializable private class BidBody(val amountCents: Long, val currency: String)
    @Serializable private class ReportBody(val reason: ReportReason, val detail: String)
    @Serializable private class AgreementReply(val agreement: NdaAgreement)
    @Serializable private class DocumentsReply(val documents: List<SignedDocument>)
    @Serializable private class RoomReply(val room: DataRoom)
    @Serializable private class QuestionBody(val question: String, val folderId: String?)
    @Serializable private class SentMessage(val conversationId: String)
    @Serializable private class ConversationsReply(val conversations: List<Conversation>)
    @Serializable private class Conversation(val id: String, val listingId: String, val role: OfferSide = OfferSide.Unknown)
}

/** The app opens listings by their whole id. Links have a slug, or a tag. */
val ListingRef.openedInApp: Boolean get() = share == null && src == null && runCatching { UUID.fromString(ref) }.isSuccess

/** What the buyer is asked to sign. */
@Serializable
data class NdaAgreement(
    val kind: NdaKind,
    /** The whole built-in NDA, or for a custom one a sentence about the seller's PDF. */
    val text: String,
    /** The custom PDF's file name. */
    val documentName: String = "",
    val sellerName: String = "",
    /** The version shown, sent back with the signature. For a custom NDA, the PDF's SHA-256. */
    val documentHash: String,
)

/** The consent every signature carries. A signature against an older version is refused. */
@Serializable data class EsignConsent(val version: String, val text: String)

@Serializable
data class SignRequest(
    val signedName: String,
    val electronicRecordsConsent: Boolean,
    val consentVersion: String,
    val documentHash: String,
)

/** A PDF of something the person signed, with its signature certificate. */
@Serializable
data class SignedDocument(
    val id: String,
    val kind: String,
    val title: String = "",
    val listingId: String,
    val role: OfferSide = OfferSide.Unknown,
    /** `preparing` or `ready`: the PDF is made in the background, usually within a minute. */
    val status: String,
    @Serializable(with = InstantSerializer::class) val signedAt: Instant,
    val filename: String = "",
    val sizeBytes: Long = 0,
    /** False for signatures from before records were kept. */
    val auditRecorded: Boolean = true,
)

/** The seller's files as the server shows them to this buyer. A folder they can't see never arrives. */
@Serializable
data class DataRoom(
    /** Only the buyer of a deal in due diligence may ask. */
    val canAsk: Boolean = false,
    val folders: List<Folder> = emptyList(),
    /** Their own questions only. */
    val questions: List<Question> = emptyList(),
) {
    @Serializable
    data class Folder(
        val id: String,
        val name: String,
        val access: FolderAccess = FolderAccess.Unknown,
        /** Files open to be read, never downloaded or shared. */
        val viewOnly: Boolean = false,
        val files: List<File> = emptyList(),
    )

    @Serializable
    data class File(
        val id: String,
        val name: String,
        val mime: String = "",
        val size: Long = 0,
        @Serializable(with = InstantSerializer::class) val createdAt: Instant,
        /** Added since their last visit. */
        val new: Boolean = false,
    )

    @Serializable
    data class Question(
        val id: String,
        /** Empty when it is about the whole room. */
        val folderName: String = "",
        val question: String,
        /** Empty until the seller answers. */
        val answer: String = "",
        val status: QuestionStatus = QuestionStatus.Unknown,
        @Serializable(with = InstantSerializer::class) val createdAt: Instant,
        /** Data-room files the seller attached to the answer. */
        val files: List<AttachedFile> = emptyList(),
    )

    @Serializable data class AttachedFile(val id: String, val name: String, val mime: String = "")
}

/** Who a folder is for. */
@Serializable(with = FolderAccessSerializer::class)
enum class FolderAccess(override val wire: String, val label: String?) : WireEnum {
    Nda("nda", "After an NDA"),
    Loi("loi", "During diligence"),
    SellerOnly("seller_only", "Shared with you"),
    Unknown("", null),
}

@Serializable(with = QuestionStatusSerializer::class)
enum class QuestionStatus(override val wire: String, val label: String) : WireEnum {
    Open("open", "Open"),
    Answered("answered", "Answered"),
    Closed("closed", "Closed"),
    Unknown("", ""),
}

@Serializable(with = ReportReasonSerializer::class)
enum class ReportReason(override val wire: String, val label: String) : WireEnum {
    Misleading("misleading", "Misleading"),
    Scam("scam", "Scam"),
    Prohibited("prohibited", "Prohibited business"),
    Ip("ip", "IP infringement"),
    Other("other", "Other"),
}

object FolderAccessSerializer : WireEnumSerializer<FolderAccess>("FolderAccess", FolderAccess.entries, FolderAccess.Unknown)
object QuestionStatusSerializer : WireEnumSerializer<QuestionStatus>("QuestionStatus", QuestionStatus.entries, QuestionStatus.Unknown)
object ReportReasonSerializer : WireEnumSerializer<ReportReason>("ReportReason", ReportReason.entries, ReportReason.Other)
