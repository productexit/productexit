package com.productexit.app.feature.inbox

import com.productexit.app.core.formatMoney
import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.HttpReply
import com.productexit.app.core.net.InstantSerializer
import com.productexit.app.core.net.UploadFile
import com.productexit.app.core.net.WireEnum
import com.productexit.app.core.net.WireEnumSerializer
import com.productexit.app.core.net.segment
import com.productexit.app.feature.common.Markdown
import com.productexit.app.feature.pages.BuyerType
import com.productexit.app.feature.pages.ProofTier
import com.productexit.app.feature.pages.proofOfFundsText
import com.productexit.app.feature.pages.ratingText
import java.math.BigDecimal
import java.math.RoundingMode
import java.time.Instant
import java.time.ZoneId
import java.time.ZoneOffset
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import java.util.Locale
import kotlinx.serialization.Serializable

/** Which side of a conversation the signed-in person is on. */
@Serializable(with = ConversationRoleSerializer::class)
enum class ConversationRole(override val wire: String) : WireEnum { Buyer("buyer"), Seller("seller"), Unknown("") }

object ConversationRoleSerializer :
    WireEnumSerializer<ConversationRole>("ConversationRole", ConversationRole.entries, ConversationRole.Unknown)

@Serializable
data class ConversationParty(
    val id: String,
    val displayName: String,
    /** Empty when there is no photo. */
    val avatarUrl: String = "",
)

/** One row of the inbox, about one listing. */
@Serializable
data class ConversationSummary(
    val id: String,
    val listingId: String,
    /** The server has already masked it when an NDA hides the name. */
    val listingName: String,
    val role: ConversationRole,
    val other: ConversationParty,
    /** Markdown. */
    val lastMessage: String,
    @Serializable(with = InstantSerializer::class) val lastMessageAt: Instant,
    val unreadCount: Int,
) {
    /** One plain line, or what was sent when there was only a file. */
    val preview: String get() = Markdown.preview(lastMessage).ifEmpty { "Sent a file" }
}

/** A file sent with a message. The server decides its type from the bytes. */
@Serializable
data class MessageAttachment(
    val id: String,
    val filename: String,
    val contentType: String,
    val sizeBytes: Long,
    /** An image or a PDF, safe to show. */
    val previewable: Boolean,
) {
    /** Shown as a picture in the message. */
    val isImage: Boolean get() = previewable && contentType.startsWith("image/")

    /** Opened in a viewer. Anything else is saved, as the website downloads it. */
    val opensInViewer: Boolean get() = isImage || (previewable && contentType == "application/pdf")

    /** "Preview report.pdf, 1.2 MB". */
    val spoken: String get() = "${if (opensInViewer) "Preview" else "Save"} $filename, ${fileSize(sizeBytes)}"
}

@Serializable
data class ChatMessage(
    val id: String,
    val senderId: String,
    /** Markdown. "Removed by Product Exit" once staff removed it. */
    val body: String,
    val removed: Boolean,
    @Serializable(with = InstantSerializer::class) val createdAt: Instant,
    val likeCount: Int,
    val likedByMe: Boolean,
    val reportedByMe: Boolean,
    val attachments: List<MessageAttachment> = emptyList(),
) {
    /** Which message is being reported, in a line: its words, or when it was sent and its files when it has none. */
    val reportPreview: String
        get() = Markdown.preview(body).ifEmpty {
            val files = attachments.joinToString(", ") { it.filename }
            "Sent ${messageTime(createdAt)}" + if (files.isEmpty()) "" else ": $files"
        }
}

/** A conversation's latest messages, oldest first, with its summary. The server has no older pages. */
@Serializable
data class Conversation(
    val id: String,
    val listingId: String,
    val listingName: String,
    val role: ConversationRole,
    val other: ConversationParty,
    val unreadCount: Int,
    val messages: List<ChatMessage>,
    /** The buyer, when the signed-in person is the seller. */
    val buyer: BuyerSummary? = null,
    /** Whether the signed-in person blocked the other. Never whether the other blocked them. */
    val blockedByMe: Boolean,
)

/** What a seller sees about a buyer. Never an email. */
@Serializable
data class BuyerSummary(
    val id: String,
    val displayName: String,
    val avatarUrl: String = "",
    val buyerType: BuyerType = BuyerType.Unknown,
    val budgetMinCents: Long? = null,
    val budgetMaxCents: Long? = null,
    val currency: String,
    val identityVerified: Boolean,
    val backgroundClear: Boolean,
    val proofOfFunds: Boolean,
    val proofTier: ProofTier = ProofTier.Unknown,
    @Serializable(with = InstantSerializer::class) val memberSince: Instant,
    val acquisitions: Int,
    val responseRateBps: Int? = null,
    val ratingAverage: Double? = null,
    val ratingCount: Int,
    val proBuyer: Boolean,
)

/** The words of the buyer card, as the website writes them. */
data class BuyerCardText(val summary: String, val rating: String, val checks: List<Check>) {
    data class Check(val text: String, val met: Boolean)

    companion object {
        /** @param backgroundChecks whether they are offered. Without them "No background check" isn't said, since nobody could have one. */
        fun of(buyer: BuyerSummary, backgroundChecks: Boolean, locale: Locale = Locale.getDefault()): BuyerCardText {
            fun money(cents: Long) = formatMoney(cents, buyer.currency, locale)
            val (min, max) = buyer.budgetMinCents to buyer.budgetMaxCents
            val budget = when {
                min != null && max != null -> "${money(min)}–${money(max)}"
                min != null -> "From ${money(min)}"
                max != null -> "Up to ${money(max)}"
                else -> null
            }
            val response = buyer.responseRateBps?.let {
                val percent = BigDecimal(it).movePointLeft(2).setScale(1, RoundingMode.HALF_UP).stripTrailingZeros().toPlainString()
                "$percent% response rate"
            } ?: "No replies yet"
            val summary = listOfNotNull(
                buyer.buyerType.label.ifEmpty { null },
                budget,
                "member since ${buyer.memberSince.atZone(ZoneOffset.UTC).year}",
                "${buyer.acquisitions} completed ${if (buyer.acquisitions == 1) "acquisition" else "acquisitions"} on Product Exit",
                response,
            ).joinToString(" · ")
            val checks = listOfNotNull(
                Check(if (buyer.identityVerified) "Identity verified" else "Identity not verified", buyer.identityVerified),
                Check(if (buyer.backgroundClear) "Background check clear" else "No background check", buyer.backgroundClear)
                    .takeIf { buyer.backgroundClear || backgroundChecks },
                Check(if (buyer.proofOfFunds) proofOfFundsText(buyer.proofTier) else "No proof of funds", buyer.proofOfFunds),
            )
            return BuyerCardText(summary, ratingText(buyer.ratingAverage, buyer.ratingCount, locale), checks)
        }
    }
}

enum class ReportReason(val wire: String, val label: String) {
    Spam("spam", "Spam or promotion"),
    Harassment("harassment", "Harassment or abuse"),
    Scam("scam", "Scam or fraud"),
    Inappropriate("inappropriate", "Inappropriate content"),
    Other("other", "Something else"),
}

/** When a message was sent: "Today, 3:04 PM", "Yesterday", "Dec 14", or "Nov 14, 2025". */
fun messageTime(
    at: Instant,
    now: Instant = Instant.now(),
    zone: ZoneId = ZoneId.systemDefault(),
    locale: Locale = Locale.getDefault(),
): String {
    val time = at.atZone(zone)
    val today = now.atZone(zone).toLocalDate()
    return when (time.toLocalDate()) {
        today -> "Today, ${DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT).withLocale(locale).format(time)}"
        today.minusDays(1) -> "Yesterday"
        else -> DateTimeFormatter.ofPattern(if (time.year == today.year) "MMM d" else "MMM d, yyyy", locale).format(time)
    }
}

/** "1.2 MB". */
fun fileSize(bytes: Long): String = when {
    bytes == 1L -> "1 byte"
    bytes < 1_000 -> "$bytes bytes"
    bytes < 999_500 -> "${(bytes + 500) / 1_000} KB"
    else -> BigDecimal(bytes).movePointLeft(6).setScale(1, RoundingMode.HALF_UP).stripTrailingZeros().toPlainString() + " MB"
}

@Serializable
private class ConversationList(val conversations: List<ConversationSummary>)

@Serializable
private class ConversationReply(val conversation: Conversation)

@Serializable
internal class CountReply(val count: Int)

/** Both fields are always sent: the server wants `details`, even empty. */
@Serializable
private class ReportBody(val reason: String, val details: String)

/** The listing inquiry endpoints. */
class MessagesApi(private val api: ApiClient) {
    /** Newest activity first. */
    suspend fun conversations(): List<ConversationSummary> = api.get<ConversationList>("/api/v1/me/conversations").conversations

    /** How many conversations have unread messages. */
    suspend fun unreadCount(): Int = api.get<CountReply>("/api/v1/me/conversations/unread").count

    /** 404 for anyone who is not the buyer or the seller. */
    suspend fun conversation(id: String): Conversation =
        api.get<ConversationReply>("/api/v1/conversations/${segment(id)}").conversation

    suspend fun markRead(id: String) = api.call("POST", "/api/v1/conversations/${segment(id)}/read")

    suspend fun like(messageId: String, like: Boolean) =
        api.call(if (like) "PUT" else "DELETE", "/api/v1/messages/${segment(messageId)}/like")

    /** Reporting twice does nothing more. */
    suspend fun report(messageId: String, reason: ReportReason, details: String) =
        api.call("POST", "/api/v1/messages/${segment(messageId)}/report", ReportBody(reason.wire, details))

    /** Only the two people in the conversation can have it. */
    suspend fun attachment(id: String): HttpReply = api.send("GET", "/api/v1/attachments/${segment(id)}")

    /** `body`, and one `files` part for each file. */
    suspend fun send(conversationId: String, body: String, files: List<UploadFile>) {
        // Success is the status: a reply this version can't read must not look like a message that wasn't sent.
        api.upload("/api/v1/conversations/${segment(conversationId)}/messages", "files", files, mapOf("body" to body))
    }
}
