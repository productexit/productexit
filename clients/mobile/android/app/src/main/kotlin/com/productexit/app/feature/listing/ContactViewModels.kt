package com.productexit.app.feature.listing

import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.ErrorCode
import com.productexit.app.core.net.UploadFile
import com.productexit.app.core.net.code
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.feature.common.userMessage
import com.productexit.app.feature.offers.lengthProblem
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

data class ReportState(
    val reason: ReportReason = ReportReason.Misleading,
    val detail: String = "",
    val problem: String? = null,
    val notice: String? = null,
    val working: Boolean = false,
    val sent: Boolean = false,
) {
    val hasEntries: Boolean get() = !sent && detail.isNotBlank()
}

/** Reporting a listing to Product Exit's staff. */
class ReportViewModel(
    private val listingId: String,
    private val api: ListingApi,
    person: Flow<String?>,
    draft: Draft,
) : PersonalViewModel(person, draft) {
    private val typed = draft
    private val _state = MutableStateFlow(ReportState())
    val state: StateFlow<ReportState> = _state.asStateFlow()

    init {
        follow()
    }

    override fun reset(userId: String?) {
        _state.value = ReportState(
            reason = ReportReason.entries.firstOrNull { it.wire == typed[REASON] } ?: ReportReason.Misleading, detail = typed[DETAIL].orEmpty(),
        )
    }

    fun setReason(reason: ReportReason) {
        typed[REASON] = reason.wire
        _state.update { it.copy(reason = reason) }
    }

    fun setDetail(text: String) {
        typed[DETAIL] = text
        _state.update { it.copy(detail = text, problem = null) }
    }

    fun submit() {
        val now = _state.value
        val detail = now.detail.trim()
        if (now.working || now.sent) return
        val problem = lengthProblem(detail, 2000)
        _state.update { it.copy(problem = problem, notice = null) }
        if (problem != null) return
        _state.update { it.copy(working = true) }
        act {
            try {
                api.report(listingId, now.reason, detail)
                typed.clear()
                _state.update { it.copy(working = false, sent = true) }
            } catch (e: ApiException) {
                _state.update {
                    when {
                        e.code == ErrorCode.CONFLICT -> it.copy(working = false, notice = "You've already reported this listing.")
                        e.code == ErrorCode.VALIDATION_FAILED -> it.copy(working = false, problem = e.userMessage())
                        // One report per person: a second try of one that arrived only says so.
                        e.mayHaveWorked -> it.copy(working = false, notice = "Your report may have been sent. ${e.userMessage()}")
                        else -> it.copy(working = false, notice = e.userMessage())
                    }
                }
            }
        }
    }

    private companion object {
        const val REASON = "reason"
        const val DETAIL = "detail"
    }
}

/** A file somebody chose, as far as it could be read. */
sealed interface PickedFile {
    val name: String

    class Read(val file: UploadFile) : PickedFile {
        override val name get() = file.name
    }

    data class Refused(override val name: String, val why: Refusal) : PickedFile

    enum class Refusal { TooLarge, Empty, Unreadable, OverLimit }

    companion object {
        const val MAX_FILES = 5
        const val MAX_BYTES = 10 * 1024 * 1024
    }
}

data class AskState(
    val text: String = "",
    val files: List<UploadFile> = emptyList(),
    val fileProblem: String? = null,
    val problem: String? = null,
    val sending: Boolean = false,
    /** The conversation to show: the question is in it, or, with [unconfirmed], may be. */
    val conversationId: String? = null,
    val unconfirmed: Boolean = false,
) {
    private val length = text.trim().let { it.codePointCount(0, it.length) }
    val textProblem: String? get() = if (length > MAX_TEXT) "Messages can be up to 4,000 characters." else null

    /** Characters left, once they are getting close. */
    val remaining: Int? get() = (MAX_TEXT - length).takeIf { it < 500 }
    val hasDraft: Boolean get() = text.isNotBlank() || files.isNotEmpty()
    val canSend: Boolean get() = hasDraft && textProblem == null && !sending

    private companion object {
        const val MAX_TEXT = 4000
    }
}

/** A question to the seller. Once it is sent, the conversation opens. */
class AskSellerViewModel(
    private val listingId: String,
    private val api: ListingApi,
    person: Flow<String?>,
    draft: Draft,
) : PersonalViewModel(person, draft) {
    private val typed = draft
    private val _state = MutableStateFlow(AskState())
    val state: StateFlow<AskState> = _state.asStateFlow()

    init {
        follow()
    }

    override fun reset(userId: String?) {
        _state.value = AskState(text = typed[TEXT].orEmpty())
    }

    fun setText(text: String) {
        if (_state.value.sending) return
        typed[TEXT] = text
        _state.update { it.copy(text = text) }
    }

    /** @param read reads the first [count][PickedFile.MAX_FILES] that still fit; the rest are only named */
    fun add(names: Int, read: suspend (index: Int, wanted: Boolean) -> PickedFile) {
        if (_state.value.sending) return
        act {
            val room = PickedFile.MAX_FILES - _state.value.files.size
            val picked = (0 until names).map { read(it, it < room) }
            if (_state.value.sending) return@act
            val files = _state.value.files.toMutableList()
            val refused = mutableListOf<PickedFile.Refused>()
            for (file in picked) when (file) {
                is PickedFile.Refused -> refused += file
                is PickedFile.Read ->
                    if (files.size < PickedFile.MAX_FILES) files += file.file else refused += PickedFile.Refused(file.name, PickedFile.Refusal.OverLimit)
            }
            _state.update { it.copy(files = files, fileProblem = refusalText(refused)) }
        }
    }

    fun remove(file: UploadFile) = _state.update { if (it.sending) it else it.copy(files = it.files - file, fileProblem = null) }

    /** Sends it once. */
    fun send() {
        val now = _state.value
        if (!now.canSend) return
        _state.update { it.copy(sending = true, problem = null, unconfirmed = false) }
        act {
            try {
                val id = api.message(listingId, now.text, now.files)
                typed.clear()
                _state.update { AskState(conversationId = id) }
            } catch (e: ApiException) {
                if (!e.mayHaveWorked) return@act _state.update { it.copy(sending = false, problem = e.userMessage()) }
                val conversation = try { api.conversation(listingId) } catch (_: ApiException) { null }
                _state.update {
                    it.copy(
                        sending = false, unconfirmed = true, conversationId = conversation,
                        problem = if (conversation != null) "We couldn't confirm it was sent. Check the conversation before you send it again."
                        else "We couldn't confirm it was sent. Look in your Inbox before you send it again.",
                    )
                }
            }
        }
    }

    /** The conversation is on screen. */
    fun conversationShown() = _state.update { it.copy(conversationId = null) }

    private companion object {
        const val TEXT = "text"
    }
}

/** One sentence per reason, naming every file. Null when none was refused. */
internal fun refusalText(refused: List<PickedFile.Refused>): String? {
    if (refused.isEmpty()) return null
    val sentences = refused.groupBy { it.why }.toSortedMap().map { (why, files) ->
        val names = andList(files.map { "\"${it.name}\"" })
        val one = files.size == 1
        when (why) {
            PickedFile.Refusal.TooLarge -> "$names ${if (one) "is" else "are"} larger than 10 MB."
            PickedFile.Refusal.Empty -> "$names ${if (one) "is" else "are"} empty."
            PickedFile.Refusal.Unreadable -> "$names couldn't be read. Check your connection and try again."
            PickedFile.Refusal.OverLimit -> "$names ${if (one) "wasn't" else "weren't"} added: a message can have up to 5 files."
        }
    }.joinToString(" ")
    return if (refused.size > 1) "${refused.size} files weren't added. $sentences" else sentences
}
