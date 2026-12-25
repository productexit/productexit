package com.productexit.app.feature.account

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.InstantSerializer
import com.productexit.app.core.net.WireEnum
import com.productexit.app.core.net.WireEnumSerializer
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.feature.common.userMessage
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import java.util.Locale
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable

@Serializable(with = ProofStatusSerializer::class)
enum class ProofStatus(override val wire: String, val label: String) : WireEnum {
    None("none", "Not added"),
    Pending("pending", "Being reviewed"),
    Verified("verified", "Verified"),
    Rejected("rejected", "Rejected"),
    Expired("expired", "Expired"),
    Unknown("?", "Unknown"),
}

object ProofStatusSerializer : WireEnumSerializer<ProofStatus>("ProofStatus", ProofStatus.entries, ProofStatus.Unknown)

/** How much a buyer has shown they can pay, in US dollars. Sellers see the tier, never an amount. */
private fun tierLabel(wire: String): String? = when (wire) {
    "under_50k" -> "Under $50k"
    "50k_250k" -> "$50k–$250k"
    "250k_1m" -> "$250k–$1m"
    "1m_plus" -> "$1m+"
    else -> null
}

/** Where the buyer's proof of funds stands. An admin reviews each statement and sets the tier. */
@Serializable
data class ProofState(
    val status: ProofStatus = ProofStatus.None,
    /** The current verified tier, even while a newer statement waits. */
    val tier: String = "",
    val rejectionReason: String = "",
    @Serializable(with = InstantSerializer::class) val expiresAt: Instant? = null,
    /** A statement is waiting for review. */
    val pending: Boolean = false,
) {
    /** On the row that opens it. */
    val label: String get() = if (status == ProofStatus.Verified) tierLabel(tier) ?: status.label else status.label

    /** What the website's proof panel says. */
    fun summary(zone: ZoneId = ZoneId.systemDefault(), locale: Locale = Locale.getDefault()): String {
        val tier = tierLabel(tier)
        return when (status) {
            ProofStatus.Verified -> {
                val until = expiresAt?.let {
                    " until " + DateTimeFormatter.ofLocalizedDate(FormatStyle.MEDIUM).withLocale(locale).format(it.atZone(zone))
                }.orEmpty()
                val waiting = if (pending) " A newer statement is waiting for review." else ""
                "Verified at ${tier ?: "your tier"}$until.$waiting"
            }
            ProofStatus.Pending -> "Your statement is waiting for review."
            ProofStatus.Rejected -> {
                val reason = if (rejectionReason.isEmpty()) "." else ": $rejectionReason"
                "Rejected$reason Upload a new statement to try again."
            }
            ProofStatus.Expired -> "Your ${tier ?: "verified"} proof of funds has expired. Upload a new statement."
            ProofStatus.None -> "You haven't added proof of funds yet."
            ProofStatus.Unknown ->
                "This version of the app doesn't know how your proof of funds stands. Update the app, or look on the website."
        }
    }
}

/** Why a file can't be a statement. The message is for the person. */
class StatementProblem(message: String) : Exception(message) {
    companion object {
        const val EMPTY = "That file is empty. Choose another one."
        const val UNSUPPORTED = "Choose a PDF or a picture of your statement."
        const val UNREADABLE = "That file couldn't be opened. If it's stored online, check your connection and try again."

        fun tooLarge(bytes: Long) = StatementProblem(
            "This file is ${sizeInWords(bytes)}. A statement can be up to ${sizeInWords(StatementFile.MAX_BYTES)}.",
        )
    }
}

/** "2.4 MB", rounded up so that a file over a limit never reads as at it. */
internal fun sizeInWords(bytes: Long): String {
    val mebibyte = 1024L * 1024
    if (bytes < mebibyte) return "${maxOf(1, (bytes + 1023) / 1024)} KB"
    val tenths = (bytes * 10 + mebibyte - 1) / mebibyte
    return if (tenths % 10 == 0L) "${tenths / 10} MB" else "${tenths / 10}.${tenths % 10} MB"
}

/** A bank or brokerage statement, ready to send: a PDF or a picture the server takes, 10 MB at most. */
class StatementFile(val name: String, val contentType: String, val bytes: ByteArray) {
    val size: String get() = sizeInWords(bytes.size.toLong())

    companion object {
        /** The server's limit. */
        const val MAX_BYTES = 10L * 1024 * 1024

        /** A picture is made smaller, so a larger one may still be read. */
        const val MAX_PICTURE_BYTES = 60L * 1024 * 1024

        /** Enough to read a long screenshot of an account, and no more than the phone can hold. */
        private const val MAX_PIXELS = 16_000_000L

        /**
         * A PDF, or a GIF or WebP picture within the limit, goes as it is. A PNG is drawn again without its metadata, so
         * where it was taken stays on the phone. Any other picture (a JPEG or HEIC photo, say), and any picture over the
         * limit, becomes a JPEG with nothing in it but the picture.
         */
        fun prepare(bytes: ByteArray, name: String, pictures: Pictures): StatementFile {
            if (bytes.isEmpty()) throw StatementProblem(StatementProblem.EMPTY)
            val clean = cleaned(name)
            val type = sniffed(bytes)
            if (type == "application/pdf" && bytes.size > MAX_BYTES) throw StatementProblem.tooLarge(bytes.size.toLong())
            if (type != null && type != "image/png" && bytes.size <= MAX_BYTES) {
                return StatementFile(withExtension(clean, type), type, bytes)
            }
            if (!pictures.recognizes(bytes)) throw StatementProblem(StatementProblem.UNSUPPORTED)
            val picture = pictures.decode(bytes, MAX_PIXELS) ?: throw StatementProblem(StatementProblem.UNREADABLE)
            if (type == "image/png") {
                val png = picture.png()
                if (png != null && png.size <= MAX_BYTES) return StatementFile(withExtension(clean, type), type, png)
            }
            var drawn = false
            for (quality in listOf(85, 70, 50, 35)) {
                val jpeg = picture.jpeg(quality) ?: continue
                drawn = true
                if (jpeg.size <= MAX_BYTES) return StatementFile(stem(clean) + ".jpg", "image/jpeg", jpeg)
            }
            throw if (drawn) StatementProblem.tooLarge(bytes.size.toLong()) else StatementProblem(StatementProblem.UNREADABLE)
        }

        /** The types the server looks for, other than JPEG. */
        private fun sniffed(bytes: ByteArray): String? {
            fun has(text: String, at: Int = 0) =
                bytes.size >= at + text.length && text.indices.all { bytes[at + it] == text[it].code.toByte() }
            return when {
                has("%PDF-") -> "application/pdf"
                has("\u0089PNG\r\n\u001A\n") -> "image/png"
                has("GIF87a") || has("GIF89a") -> "image/gif"
                has("RIFF") && has("WEBP", 8) -> "image/webp"
                else -> null
            }
        }

        private val extension = Regex("""\.[A-Za-z0-9]{1,8}$""")

        private fun stem(name: String) = name.replace(extension, "").ifEmpty { "statement" }

        private fun withExtension(name: String, type: String) =
            if (extension.containsMatchIn(name)) name else "$name.${type.substringAfter('/')}"

        /** The file's own name, short enough for the form around it. */
        private fun cleaned(name: String): String {
            val base = name.substringAfterLast('/').filterNot { it.isISOControl() }.trim()
            if (base.length <= 100) return base.ifEmpty { "statement" }
            return base.take(90).trimEnd { it.isSurrogate() } + extension.find(base)?.value.orEmpty()
        }
    }
}

/** A file as it was picked. */
class PickedFile(val name: String, val bytes: ByteArray)

class ProofOfFundsState(
    /** Null until read. */
    val proof: ProofState? = null,
    /** Why reading where it stands failed. */
    val loadError: String? = null,
    val refreshing: Boolean = false,
    /** The statement to send. */
    val file: StatementFile? = null,
    val opening: Boolean = false,
    val busy: Boolean = false,
    val notice: String? = null,
    /** The last statement chosen has been sent. */
    val uploaded: Boolean = false,
) {
    fun copy(
        proof: ProofState? = this.proof, loadError: String? = this.loadError, refreshing: Boolean = this.refreshing,
        file: StatementFile? = this.file, opening: Boolean = this.opening, busy: Boolean = this.busy, notice: String? = this.notice,
        uploaded: Boolean = this.uploaded,
    ) = ProofOfFundsState(proof, loadError, refreshing, file, opening, busy, notice, uploaded)
}

/** Sends a statement for an admin to review. Sellers then see the tier, never the amount. */
class ProofOfFundsViewModel(private val account: AccountApi, private val pictures: Pictures) : ViewModel() {
    var state by mutableStateOf(ProofOfFundsState())
        private set

    fun load() {
        if (state.refreshing || state.busy) return
        state = state.copy(refreshing = true, loadError = null)
        viewModelScope.launch {
            state = try {
                state.copy(proof = account.buyerProfile().proof, refreshing = false)
            } catch (e: ApiException) {
                state.copy(loadError = e.userMessage(), refreshing = false)
            }
        }
    }

    /** @param read reads the picked file, on a background thread. It throws a [StatementProblem] when it can't. */
    fun choose(read: () -> PickedFile) {
        if (state.busy || state.opening) return
        state = state.copy(opening = true, notice = null, uploaded = false)
        viewModelScope.launch {
            state = try {
                val chosen = withContext(Dispatchers.IO) { read().let { StatementFile.prepare(it.bytes, it.name, pictures) } }
                state.copy(file = chosen, opening = false)
            } catch (e: StatementProblem) {
                state.copy(file = null, opening = false, notice = e.message)
            }
        }
    }

    fun upload() {
        val file = state.file ?: return
        if (state.busy) return
        val wasWaiting = state.proof?.pending
        state = state.copy(busy = true, notice = null)
        viewModelScope.launch {
            state = try {
                val proof = send(file, wasWaiting)
                state.copy(proof = proof, file = null, uploaded = true, busy = false)
            } catch (e: ApiException) {
                val doubt = if (e.mayHaveWorked && wasWaiting != false) {
                    " We couldn't tell whether your statement arrived. Uploading it again replaces the one waiting for review."
                } else {
                    ""
                }
                state.copy(notice = e.userMessage() + doubt, busy = false)
            }
        }
    }

    private suspend fun send(file: StatementFile, wasWaiting: Boolean?): ProofState = try {
        account.upload(file).proof
    } catch (e: ApiException) {
        // Only a statement that is waiting now, and wasn't before, can be this one.
        if (!e.mayHaveWorked || wasWaiting != false) throw e
        val latest = try {
            account.buyerProfile().proof
        } catch (_: ApiException) {
            throw e
        }
        if (latest.pending) latest else throw e
    }
}
