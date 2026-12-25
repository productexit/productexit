package com.productexit.app.feature.inbox

import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.status
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.core.userId
import com.productexit.app.feature.blocks.BlockChange
import com.productexit.app.feature.blocks.Blocking
import com.productexit.app.feature.blocks.BlocksRepository
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.userMessage
import java.io.File
import java.io.IOException
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** A form to report one message. */
data class ReportState(
    val messageId: String,
    /** The message, in a line, so they know which one. */
    val preview: String,
    val reason: ReportReason? = null,
    val details: String = "",
    val reasonProblem: String? = null,
    /** Why it wasn't sent. */
    val problem: String? = null,
    val working: Boolean = false,
) {
    val hasChanges: Boolean get() = reason != null || details.isNotBlank()
    val detailsLeft: Int get() = MAX_DETAILS - details.codePointCount(0, details.length)
    val detailsProblem: String? get() = "Details can be up to 500 characters.".takeIf { detailsLeft < 0 }

    private companion object {
        const val MAX_DETAILS = 500
    }
}

/** An attachment that has been fetched, to show or to save. */
data class ReadyFile(val attachment: MessageAttachment, val file: File)

data class ThreadState(
    val thread: Loadable<Conversation> = Loadable.Loading,
    /** Why a like didn't change, or that a report was sent. */
    val notice: String? = null,
    /** Messages whose like is being changed. */
    val liking: Set<String> = emptySet(),
    /** Whether background checks are offered, for the buyer's card. */
    val backgroundChecks: Boolean = false,
    /** The attachment being fetched. */
    val opening: String? = null,
    val ready: ReadyFile? = null,
    val fileProblem: String? = null,
    val report: ReportState? = null,
) {
    val conversation: Conversation? get() = (thread as? Loadable.Loaded)?.value
}

/**
 * One conversation: reading it, replying, liking and reporting messages. Loaded, it is marked read.
 *
 * @param owner whose conversation it is. When they leave, all of it goes, the draft too.
 * @param saveFile keeps an opened file where a viewer can read it.
 * @param onRead told when the server has marked it read.
 */
class ThreadViewModel(
    val owner: String,
    private val id: String,
    private val messages: MessagesApi,
    private val session: SessionRepository,
    private val blocks: BlocksRepository,
    private val saved: SavedStateHandle,
    private val offersBackgroundChecks: suspend () -> Boolean,
    private val saveFile: suspend (String, ByteArray) -> File,
    private val onRead: (String) -> Unit,
) : ViewModel() {
    private val _state = MutableStateFlow(ThreadState())
    val state: StateFlow<ThreadState> = _state.asStateFlow()

    /** Leaving the screen must not cut a message off half sent. */
    val composer = Composer(saved) { body, files -> withContext(NonCancellable) { messages.send(id, body, files) } }

    val blocking = Blocking(blocks, session)

    private var latest = 0
    private var knowsSettings = false
    private val isTheirs get() = session.current?.user?.id == owner

    init {
        viewModelScope.launch { session.state.userId().collect { if (it != owner) forget() } }
    }

    private fun forget() {
        latest++
        _state.value = ThreadState()
        composer.clear()
        saveReport(null)
        blocking.dismiss()
    }

    /** Reads it, and marks it read when it has unread messages. Call it only while it is on screen. */
    suspend fun load() {
        if (!isTheirs) return
        val mine = ++latest
        if (_state.value.thread is Loadable.Failed) _state.update { it.copy(thread = Loadable.Loading) }
        try {
            val conversation = messages.conversation(id)
            if (mine != latest || !isTheirs) return
            blocks.learned(conversation.other.id, conversation.blockedByMe)
            _state.update { it.copy(thread = Loadable.Loaded(conversation)) }
            restoreReport(conversation)
            if (conversation.unreadCount > 0) markRead()
            if (conversation.role == ConversationRole.Seller && !knowsSettings) loadSettings()
        } catch (e: ApiException) {
            if (mine != latest || !isTheirs) return
            _state.update { now ->
                val shown = now.thread as? Loadable.Loaded
                now.copy(
                    thread = when {
                        shown != null -> shown.copy(refreshing = false, refreshError = e.userMessage())
                        e.status == 404 -> Loadable.Failed("This conversation doesn't exist, or it isn't yours.", gone = true)
                        else -> Loadable.Failed(e.userMessage())
                    },
                )
            }
        }
    }

    fun refresh() {
        _state.update { now -> (now.thread as? Loadable.Loaded)?.let { now.copy(thread = it.copy(refreshing = true)) } ?: now }
        viewModelScope.launch { load() }
    }

    fun send() {
        viewModelScope.launch { sendNow() }
    }

    /** Sends the reply, then reads the conversation again so that it shows. A failure is on the composer. */
    internal suspend fun sendNow(): Boolean {
        if (_state.value.conversation?.blockedByMe != false || !composer.state.canSend) return false
        val sent = composer.send()
        load() // Also after a failure: it may have arrived.
        return sent
    }

    // Messages

    fun isMine(message: ChatMessage) = message.senderId == owner

    /** Only others' messages can be liked, and not once they were removed. */
    fun canLike(message: ChatMessage) = !isMine(message) && !message.removed

    /** Others' messages, once each. */
    fun canReport(message: ChatMessage) = canLike(message) && !message.reportedByMe

    fun like(message: ChatMessage) {
        viewModelScope.launch { toggleLike(message) }
    }

    internal suspend fun toggleLike(message: ChatMessage) {
        if (!canLike(message) || !isTheirs || message.id in _state.value.liking) return
        val like = !message.likedByMe
        _state.update { it.copy(liking = it.liking + message.id, notice = null) }
        val problem = try {
            messages.like(message.id, like)
            null
        } catch (e: ApiException) {
            "${if (like) "Couldn't like it" else "Couldn't take the like away"}. ${e.userMessage()}"
        }
        if (!isTheirs) return
        if (problem == null) {
            update(message.id) {
                if (it.likedByMe == like) it else it.copy(likedByMe = like, likeCount = maxOf(0, it.likeCount + if (like) 1 else -1))
            }
        }
        _state.update { it.copy(liking = it.liking - message.id, notice = problem) }
    }

    /** Changes one message on screen. A load on its way is from before it, so its answer is dropped. */
    private fun update(messageId: String, change: (ChatMessage) -> ChatMessage) {
        latest++
        _state.update { now ->
            val shown = now.thread as? Loadable.Loaded ?: return@update now
            val conversation = shown.value.copy(messages = shown.value.messages.map { if (it.id == messageId) change(it) else it })
            now.copy(thread = shown.copy(value = conversation, refreshing = false))
        }
    }

    // Reporting

    fun report(message: ChatMessage) {
        if (canReport(message)) setReport(ReportState(message.id, message.reportPreview))
    }

    fun editReport(reason: ReportReason? = null, details: String? = null) {
        val now = _state.value.report?.takeIf { !it.working } ?: return
        setReport(
            now.copy(
                reason = reason ?: now.reason, details = details ?: now.details,
                reasonProblem = now.reasonProblem.takeIf { reason == null },
            ),
        )
    }

    fun closeReport() {
        if (_state.value.report?.working != true) setReport(null)
    }

    fun submitReport() {
        viewModelScope.launch { sendReport() }
    }

    internal suspend fun sendReport(): Boolean {
        val form = _state.value.report ?: return false
        if (form.working || form.detailsProblem != null || !isTheirs) return false
        val reason = form.reason ?: run {
            setReport(form.copy(reasonProblem = "Choose a reason."))
            return false
        }
        setReport(form.copy(working = true, problem = null))
        try {
            messages.report(form.messageId, reason, form.details.trim())
        } catch (e: ApiException) {
            if (isTheirs) setReport(form.copy(problem = e.userMessage()))
            return false
        }
        if (!isTheirs) return false
        setReport(null)
        update(form.messageId) { it.copy(reportedByMe = true) }
        _state.update { it.copy(notice = "Reported. Our team will review it.") }
        return true
    }

    private fun setReport(report: ReportState?) {
        saveReport(report)
        _state.update { it.copy(report = report) }
    }

    private fun saveReport(report: ReportState?) {
        saved[REPORT] = report?.let { arrayListOf(it.messageId, it.reason?.name.orEmpty(), it.details.take(2_000)) }
    }

    /** After the process ended with the form open. */
    private fun restoreReport(conversation: Conversation) {
        val (messageId, reason, details) = saved.get<ArrayList<String>>(REPORT) ?: return
        if (_state.value.report != null) return
        val message = conversation.messages.firstOrNull { it.id == messageId && canReport(it) } ?: return saveReport(null)
        setReport(ReportState(messageId, message.reportPreview, ReportReason.entries.firstOrNull { it.name == reason }, details))
    }

    // Blocking

    fun askToUnblock() = _state.value.conversation?.let { blocking.ask(BlockChange.Unblock, it.other.id, it.other.displayName) }

    fun confirmBlock() {
        viewModelScope.launch { if (blocking.confirm()) load() }
    }

    // Attachments

    suspend fun bytes(attachment: MessageAttachment): ByteArray = messages.attachment(attachment.id).bytes

    /** Fetches it. Then `ready` holds it. */
    fun open(attachment: MessageAttachment) {
        if (_state.value.opening != null) return
        _state.update { it.copy(opening = attachment.id, fileProblem = null) }
        viewModelScope.launch {
            var ready: ReadyFile? = null
            val problem = try {
                ready = ReadyFile(attachment, saveFile(attachment.filename, bytes(attachment)))
                null
            } catch (e: ApiException) {
                "${attachment.filename} couldn't be opened. ${e.userMessage()}"
            } catch (_: IOException) {
                "${attachment.filename} couldn't be opened. There may be no space left on this phone."
            }
            if (isTheirs) _state.update { it.copy(opening = null, ready = ready, fileProblem = problem) } else ready?.file?.delete()
        }
    }

    fun fileTaken() = _state.update { it.copy(ready = null) }

    fun fileFailed(problem: String?) = _state.update { it.copy(fileProblem = problem) }

    // Plumbing

    private suspend fun markRead() {
        try {
            messages.markRead(id)
        } catch (_: ApiException) {
            return // The next load tries again.
        }
        if (!isTheirs) return
        _state.update { now ->
            val shown = now.thread as? Loadable.Loaded ?: return@update now
            now.copy(thread = shown.copy(value = shown.value.copy(unreadCount = 0)))
        }
        onRead(id)
    }

    private suspend fun loadSettings() = try {
        val offered = offersBackgroundChecks()
        knowsSettings = true
        _state.update { it.copy(backgroundChecks = offered) }
    } catch (_: ApiException) {
        // The card then doesn't mention them.
    }

    private companion object {
        const val REPORT = "report"
    }
}

/** Instead of the composer, while they have blocked the other person. */
val Conversation.blockedLine: String?
    get() = if (blockedByMe) "You blocked ${other.displayName}, so neither of you can send messages here. Unblock them to reply." else null
