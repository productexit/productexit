package com.productexit.app.feature.inbox

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.input.TextFieldValue
import androidx.lifecycle.SavedStateHandle
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.UploadFile
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.feature.common.userMessage

/** A file the person picked, not read yet. */
class PickedFile(
    val name: String,
    /** Null when whoever holds it doesn't say. */
    val size: Long?,
    val contentType: String,
    /** What to say when [read] gives nothing, instead of the usual sentence. */
    val unreadable: String? = null,
    /** At most a byte more than the limit, or null when it can't be read. */
    val read: suspend () -> ByteArray?,
)

/** @param sending while true nothing can change: what is on screen is what is being sent. */
data class ComposerState(
    val input: TextFieldValue = TextFieldValue(),
    val files: List<UploadFile> = emptyList(),
    /** Files are being read. */
    val reading: Boolean = false,
    /** Why a file wasn't added, naming it. */
    val fileProblem: String? = null,
    val sending: Boolean = false,
    /** Why the last send failed. */
    val sendProblem: String? = null,
) {
    /** Something would be lost by leaving. */
    val hasDraft: Boolean get() = input.text.isNotBlank() || files.isNotEmpty()

    val bodyProblem: String? get() = "Messages can be up to 4,000 characters.".takeIf { bodyLength(input.text) > Composer.MAX_BODY }

    /** Characters left, once they are getting close. */
    val remaining: Int? get() = (Composer.MAX_BODY - bodyLength(input.text)).takeIf { it < 500 }

    val canSend: Boolean get() = hasDraft && bodyProblem == null && !sending && !reading
}

/** As the server counts: without the space around it, in code points. */
internal fun bodyLength(text: String): Int = text.trim().let { it.codePointCount(0, it.length) }

/**
 * A message being written: its markdown and its files, and sending them. Nothing is lost when sending fails.
 * The words survive the process ending; files have to be picked again, and it says which.
 *
 * Call it on the main thread only.
 */
class Composer(private val saved: SavedStateHandle, private val upload: suspend (String, List<UploadFile>) -> Unit) {
    var state by mutableStateOf(restored())
        private set

    private var photos = 0

    /** Goes up when everything is dropped, so that nothing on its way comes back. */
    private var round = 0

    fun edit(input: TextFieldValue) {
        if (state.sending) return
        if (input.text != state.input.text) saved[TEXT] = input.text.take(MAX_SAVED)
        state = state.copy(input = input)
    }

    fun format(format: MarkdownFormat) = edit(format.apply(state.input))

    /** A name for the next photo: its own could say when it was taken. */
    fun nextPhotoName(): String = "Photo ${++photos}.jpg"

    /** Adds as many as fit. Each is read only once it is known to have room, and names in `fileProblem` say what was refused. */
    suspend fun add(picked: List<PickedFile>) {
        if (state.sending || state.reading || picked.isEmpty()) return
        val mine = round
        state = state.copy(reading = true, fileProblem = null)
        val refused = mutableListOf<Refused>()
        val added = mutableListOf<UploadFile>()
        for (file in picked) {
            val bytes = when {
                state.files.size + added.size >= MAX_FILES -> null.also { refused += Refused(file, Reason.OverLimit) }
                (file.size ?: 1) > MAX_FILE_BYTES -> null.also { refused += Refused(file, Reason.TooLarge) }
                else -> file.read() ?: null.also { refused += Refused(file, Reason.Unreadable) }
            } ?: continue
            when {
                bytes.size > MAX_FILE_BYTES -> refused += Refused(file, Reason.TooLarge)
                bytes.isEmpty() -> refused += Refused(file, Reason.Empty)
                else -> added += UploadFile(file.name, file.contentType, bytes)
            }
        }
        if (mine != round) return
        setFiles(state.files + added)
        state = state.copy(reading = false, fileProblem = problem(refused))
    }

    /** For a picker that couldn't even open. */
    fun couldNotAdd(problem: String) {
        state = state.copy(fileProblem = problem)
    }

    fun remove(file: UploadFile) {
        if (state.sending) return
        setFiles(state.files - file)
        state = state.copy(fileProblem = null)
    }

    /**
     * Sends once, however often it is tapped. On success the composer is empty again.
     * @return whether the server took it. If not, `sendProblem` says why.
     */
    suspend fun send(): Boolean {
        val now = state
        if (!now.canSend) return false
        val mine = round
        state = now.copy(sending = true, sendProblem = null)
        val problem = try {
            upload(now.input.text, now.files)
            null
        } catch (e: ApiException) {
            if (e.mayHaveWorked) UNCONFIRMED else e.userMessage()
        }
        if (mine != round) return false
        if (problem == null) clear() else state = state.copy(sending = false, sendProblem = problem)
        return problem == null
    }

    fun clear() {
        round++
        saved.remove<String>(TEXT)
        saved.remove<ArrayList<String>>(FILES)
        state = ComposerState()
    }

    private fun setFiles(files: List<UploadFile>) {
        saved[FILES] = ArrayList(files.map { it.name })
        state = state.copy(files = files)
    }

    private fun restored(): ComposerState {
        val text = saved.get<String>(TEXT).orEmpty()
        val files = saved.get<ArrayList<String>>(FILES).orEmpty()
        saved.remove<ArrayList<String>>(FILES)
        return ComposerState(
            input = TextFieldValue(text, TextRange(text.length)),
            fileProblem = if (files.isEmpty()) null else "Attach ${quoted(files)} again: only your words were kept.",
        )
    }

    internal enum class Reason { TooLarge, Empty, Unreadable, OverLimit }
    internal class Refused(val file: PickedFile, val reason: Reason)

    companion object {
        /** The server's limits, checked here so people hear of them before uploading. The website and the iPhone app have the same. */
        const val MAX_BODY = 4000
        const val MAX_FILES = 5
        const val MAX_FILE_BYTES = 10 * 1024 * 1024

        const val UNCONFIRMED = "We couldn't confirm it was sent. Check the conversation before you send it again."

        /** The system can't save much, and a longer text can't be sent anyway. */
        private const val MAX_SAVED = 20_000
        private const val TEXT = "composer.text"
        private const val FILES = "composer.files"

        private fun quoted(names: List<String>): String {
            val quoted = names.map { "\"$it\"" }
            return if (quoted.size < 2) quoted.joinToString("") else quoted.dropLast(1).joinToString(", ") + " and " + quoted.last()
        }

        /** One sentence for each reason, naming every file. Null when none was refused. */
        internal fun problem(refused: List<Refused>): String? {
            if (refused.isEmpty()) return null
            val sentences = Reason.entries.flatMap { reason ->
                val (own, usual) = refused.filter { it.reason == reason }.partition { reason == Reason.Unreadable && it.file.unreadable != null }
                val names = quoted(usual.map { it.file.name })
                val one = usual.size == 1
                val sentence = when {
                    usual.isEmpty() -> null
                    reason == Reason.TooLarge -> "$names ${if (one) "is" else "are"} larger than 10 MB."
                    reason == Reason.Empty -> "$names ${if (one) "is" else "are"} empty."
                    reason == Reason.Unreadable -> "$names couldn't be read. If it's stored online, check your connection and try again."
                    else -> "$names ${if (one) "wasn't" else "weren't"} added: a message can have up to 5 files."
                }
                own.mapNotNull { it.file.unreadable }.distinct() + listOfNotNull(sentence)
            }
            val all = sentences.joinToString(" ")
            return if (refused.size > 1) "${refused.size} files weren't added. $all" else all
        }
    }
}
