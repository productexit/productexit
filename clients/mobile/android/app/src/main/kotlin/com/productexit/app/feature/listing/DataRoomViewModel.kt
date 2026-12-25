package com.productexit.app.feature.listing

import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.ErrorCode
import com.productexit.app.core.net.code
import com.productexit.app.core.net.isGone
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.userMessage
import java.io.File
import java.text.NumberFormat
import java.util.Locale
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

data class DataRoomState(
    val question: String = "",
    /** Null for the whole room. */
    val folderId: String? = null,
    val asking: Boolean = false,
    val questionProblem: String? = null,
    /** What went wrong with a question or a file. */
    val notice: String? = null,
    /** What went right. */
    val done: String? = null,
    val sending: Boolean = false,
    /** The question being closed. */
    val closing: String? = null,
    /** The file being fetched. */
    val opening: String? = null,
    /** For another app to show. */
    val ready: ReadyFile? = null,
    /** From a view-only folder: shown in the app, and given to no other. */
    val viewing: Viewing? = null,
) {
    data class Viewing(val name: String, val file: ReadyFile)
}

/** What a seller shares with this buyer. The server checks access on every request. */
class DataRoomViewModel(
    private val listingId: String,
    private val api: ListingApi,
    private val save: suspend (name: String, bytes: ByteArray) -> File,
    person: Flow<String?>,
    draft: Draft,
) : PersonalViewModel(person, draft) {
    private val typed = draft
    private val room = Loader(::act) { api.dataRoom(listingId) }
    val page: StateFlow<Loadable<DataRoom>> = room.state
    private val _state = MutableStateFlow(DataRoomState())
    val state: StateFlow<DataRoomState> = _state.asStateFlow()

    init {
        follow()
    }

    override fun reset(userId: String?) {
        val question = typed[QUESTION].orEmpty()
        _state.value = DataRoomState(question = question, asking = question.isNotEmpty())
        room.reset()
        if (userId != null) room.load()
    }

    fun refresh(pulled: Boolean = false) = room.load(pulled)

    // Questions

    fun startAsking() = _state.update { it.copy(asking = true, done = null, notice = null) }

    fun discardQuestion() {
        typed.clear()
        _state.update { it.copy(asking = false, question = "", folderId = null, questionProblem = null, notice = null) }
    }

    fun setQuestion(text: String) {
        val capped = capped(text)
        typed[QUESTION] = capped
        _state.update { it.copy(question = capped, questionProblem = null) }
    }

    fun setFolder(id: String?) = _state.update { it.copy(folderId = id) }

    /** Sends the question once. */
    fun ask() {
        val now = _state.value
        val text = now.question.trim()
        if (now.sending) return
        if (text.isEmpty()) return _state.update { it.copy(questionProblem = "Type your question.") }
        val before = room.value?.questions.orEmpty().map { it.id }.toSet()
        _state.update { it.copy(sending = true, questionProblem = null, notice = null, done = null) }
        act {
            try {
                room.set(api.ask(listingId, text, now.folderId))
                asked()
            } catch (e: ApiException) {
                when {
                    e.mayHaveWorked -> {
                        val fresh = room.readNow()
                        if (fresh?.questions?.any { it.id !in before && it.question.trim() == text } == true) asked()
                        else _state.update {
                            it.copy(
                                notice = if (fresh != null) "Your question didn't go through. You can send it again."
                                else "Your question may have been sent. Look at the data room again before you send it another time.",
                            )
                        }
                    }
                    e.code == ErrorCode.VALIDATION_FAILED || e.code == "OBJECTIONABLE_CONTENT" ->
                        _state.update { it.copy(questionProblem = e.userMessage()) }
                    else -> {
                        _state.update { it.copy(notice = e.userMessage()) }
                        // The room went, or their place in it did.
                        if (e.isGone) room.readNow()
                    }
                }
            }
            _state.update { it.copy(sending = false) }
        }
    }

    private fun asked() {
        typed.clear()
        _state.update { it.copy(asking = false, question = "", folderId = null, done = "Question sent to the seller.") }
    }

    fun close(questionId: String) {
        if (_state.value.closing != null) return
        _state.update { it.copy(closing = questionId, notice = null, done = null) }
        act {
            try {
                room.set(api.closeQuestion(listingId, questionId))
            } catch (e: ApiException) {
                // Gone means the question, not the room. Closing twice does no harm, so the room only has to be read again.
                if (e.code != ErrorCode.NOT_FOUND) _state.update { it.copy(notice = e.userMessage()) }
                room.readNow()
            }
            _state.update { it.copy(closing = null) }
        }
    }

    // Files

    /** Another app may show it unless its folder is view only. A file this room doesn't list counts as view only. */
    fun isViewOnly(fileId: String): Boolean =
        room.value?.folders.orEmpty().none { folder -> !folder.viewOnly && folder.files.any { it.id == fileId } }

    fun open(fileId: String, name: String, mime: String) {
        if (_state.value.opening != null) return
        _state.update { it.copy(opening = fileId, notice = null, done = null) }
        val viewOnly = isViewOnly(fileId)
        act {
            try {
                // Handing it to another app is a download, and the server says no when the folder has become view only.
                val reply = api.dataRoomFile(fileId, download = !viewOnly)
                val type = contentType(name, mime.ifEmpty { reply.contentType.orEmpty() }, reply.bytes)
                val file = ReadyFile(save(fileName(name, type, reply.bytes), reply.bytes), type)
                _state.update {
                    if (viewOnly) it.copy(opening = null, viewing = DataRoomState.Viewing(name, file)) else it.copy(opening = null, ready = file)
                }
            } catch (e: ApiException) {
                val text = if (e.code == VIEW_ONLY) "This folder is view only: downloading and sharing are turned off." else e.userMessage()
                _state.update { it.copy(opening = null, notice = text) }
                // The seller changed the folder, or took the file away, since the room was read.
                if (e.code == VIEW_ONLY || e.code == ErrorCode.NOT_FOUND) room.readNow()
            }
        }
    }

    fun shown() = _state.update { it.copy(ready = null) }

    fun cannotShow() = _state.update { it.copy(ready = null, notice = NO_APP) }

    fun closeViewer() {
        _state.value.viewing?.file?.file?.delete()
        _state.update { it.copy(viewing = null) }
    }

    override fun onCleared() {
        _state.value.viewing?.file?.file?.delete()
    }

    companion object {
        const val MAX_QUESTION = 4000
        const val VIEW_ONLY_TEXT = "View only. Downloading and sharing are turned off. This is a deterrent, not a lock: " +
            "a determined person can still copy what the screen shows."
        const val NO_APP = "No app on this phone can open that file."
        private const val VIEW_ONLY = "VIEW_ONLY"
        private const val QUESTION = "question"

        /** The question as typed, cut at the server's limit, which counts code points. */
        fun capped(text: String): String =
            if (text.codePointCount(0, text.length) <= MAX_QUESTION) text else text.substring(0, text.offsetByCodePoints(0, MAX_QUESTION))

        /** "120 of 4,000". */
        fun count(text: String, locale: Locale = Locale.getDefault()): String {
            val number = NumberFormat.getIntegerInstance(locale)
            return "${number.format(text.codePointCount(0, text.length))} of ${number.format(MAX_QUESTION)}"
        }
    }
}
