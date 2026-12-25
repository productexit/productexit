package com.productexit.app.feature.pages

import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.code
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.core.userId
import com.productexit.app.feature.blocks.Blocking
import com.productexit.app.feature.blocks.BlocksRepository
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.userMessage
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** What the person reviewed can do about a review: one public reply, or a report to staff. */
enum class AnswerKind {
    Reply, Report;

    companion object {
        private const val MAX = 1000

        /** What is wrong with the text, by the server's rule: 1 to 1,000 characters once trimmed. */
        fun problem(text: String): String? = text.trim().let { it.codePointCount(0, it.length) }.let {
            when {
                it == 0 -> "Write something first."
                it > MAX -> "Use at most 1,000 characters."
                else -> null
            }
        }
    }
}

/** The one answer being written, under its review. */
data class AnswerForm(
    val reviewId: String,
    val kind: AnswerKind,
    val text: String = "",
    val problem: String? = null,
    val sending: Boolean = false,
)

data class ProfileState(
    /** Who is signed in. */
    val me: String? = null,
    val profile: Loadable<PublicProfile> = Loadable.Loading,
    /** Every review loaded so far, newest first. */
    val reviews: List<Review> = emptyList(),
    /** More are on the server. */
    val hasMore: Boolean = false,
    val loadingMore: Boolean = false,
    val moreError: String? = null,
    /** Reviews they reported here. */
    val reported: Set<String> = emptySet(),
    val answer: AnswerForm? = null,
    /** Whether they blocked this person, or null until that is known. */
    val blocked: Boolean? = null,
    /** Why it couldn't be found out. */
    val blocksError: String? = null,
)

/** One person's public profile, with every review, and, when it is theirs, a way to answer each. Works signed out. */
class ProfileViewModel(
    val userId: String,
    private val profiles: ProfilesApi,
    private val blocks: BlocksRepository,
    private val session: SessionRepository,
    private val saved: SavedStateHandle,
) : ViewModel() {
    val blocking = Blocking(blocks, session)
    private val _state = MutableStateFlow(ProfileState(me = session.current?.user?.id, answer = restored()))
    val state: StateFlow<ProfileState> = _state.asStateFlow()
    private var latest = 0

    /** Null until more have been asked for; its cursor is null at the end. */
    private var page: ReviewPage? = null
    private val me: String? get() = session.current?.user?.id

    init {
        forgetWhenPersonLeaves(session, saved) {
            keep(null)
            _state.update { it.copy(answer = null, reported = emptySet()) }
        }
        viewModelScope.launch {
            session.state.userId().collect { user ->
                blocking.dismiss()
                _state.update { it.copy(me = user, blocked = null, blocksError = null) }
                loadBlocks()
            }
        }
        // Another screen may block or unblock them.
        viewModelScope.launch { blocks.ids.collect { ids -> if (ids != null) _state.update { it.copy(blocked = userId in ids, blocksError = null) } } }
        refresh()
    }

    fun isMine(state: ProfileState) = state.me == userId

    /** Only the person reviewed. */
    fun canReport(state: ProfileState, review: Review) = isMine(state) && review.revieweeId == userId && review.id !in state.reported

    /** Once only. */
    fun canReply(state: ProfileState, review: Review) = isMine(state) && review.revieweeId == userId && review.reply == null

    fun refresh() {
        viewModelScope.launch { load() }
    }

    suspend fun load() {
        val mine = ++latest
        _state.update { it.copy(profile = it.profile.loading()) }
        try {
            val profile = profiles.profile(userId)
            if (mine != latest) return
            page = null
            val shown = profile.reviews.filter { it.isShown }
            _state.update {
                it.copy(
                    profile = Loadable.Loaded(profile), reviews = shown, hasMore = shown.size < profile.track.ratingCount,
                    loadingMore = false, moreError = null,
                )
            }
            closeAnswered()
        } catch (e: ApiException) {
            if (mine == latest) _state.update { it.copy(profile = it.profile.failed(e, gone = "This account may have been removed.")) }
        }
    }

    fun retryBlocks() {
        viewModelScope.launch { loadBlocks() }
    }

    /** Only the person signed in can have blocked anyone, and never themselves. */
    internal suspend fun loadBlocks() {
        val asked = me ?: return
        if (asked == userId) return
        _state.update { it.copy(blocksError = null) }
        try {
            blocks.list() // [BlocksRepository.ids] tells the rest.
        } catch (e: ApiException) {
            if (me == asked) {
                _state.update {
                    if (it.blocked != null) it
                    else it.copy(blocksError = "We couldn't check whether you blocked this person. ${e.userMessage()}")
                }
            }
        }
    }

    fun confirmBlock() {
        viewModelScope.launch { blocking.confirm() }
    }

    fun loadMore() {
        viewModelScope.launch { loadMoreNow() }
    }

    suspend fun loadMoreNow() {
        if (!_state.value.hasMore || _state.value.loadingMore) return
        val generation = latest
        _state.update { it.copy(loadingMore = true, moreError = null) }
        try {
            val next = profiles.reviews(userId, page?.nextCursor)
            if (generation != latest) return
            page = next
            _state.update { now ->
                val known = now.reviews.map { it.id }.toSet()
                now.copy(
                    reviews = now.reviews + next.reviews.filter { it.isShown && it.id !in known },
                    hasMore = !next.nextCursor.isNullOrEmpty(),
                )
            }
        } catch (e: ApiException) {
            if (generation == latest) _state.update { it.copy(moreError = "Couldn't load more reviews. ${e.userMessage()}") }
        } finally {
            if (generation == latest) _state.update { it.copy(loadingMore = false) }
        }
    }

    // Answering a review

    /** Opens the form under a review. */
    fun answer(review: Review, kind: AnswerKind) {
        if (_state.value.answer?.sending == true) return
        setAnswer(AnswerForm(review.id, kind))
    }

    fun edit(text: String) {
        val now = _state.value.answer ?: return
        if (!now.sending) setAnswer(now.copy(text = text, problem = null))
    }

    fun closeAnswer() {
        if (_state.value.answer?.sending != true) setAnswer(null)
    }

    fun submit() {
        viewModelScope.launch { submitNow() }
    }

    /** @return whether the server took it. */
    suspend fun submitNow(): Boolean {
        val now = _state.value
        val form = now.answer ?: return false
        val review = now.reviews.firstOrNull { it.id == form.reviewId } ?: return false
        val allowed = if (form.kind == AnswerKind.Reply) canReply(now, review) else canReport(now, review)
        if (form.sending || !allowed) return false
        val problem = AnswerKind.problem(form.text)
        setAnswer(form.copy(problem = problem, sending = problem == null))
        if (problem != null) return false
        val text = form.text.trim()
        try {
            when (form.kind) {
                AnswerKind.Reply -> {
                    val updated = profiles.reply(review.id, text)
                    if (me != userId) return false
                    _state.update { state -> state.copy(reviews = state.reviews.map { if (it.id == updated.id) updated else it }) }
                }
                AnswerKind.Report -> {
                    profiles.report(review.id, text)
                    if (me != userId) return false
                    _state.update { it.copy(reported = it.reported + review.id) }
                }
            }
            setAnswer(null)
            return true
        } catch (e: ApiException) {
            if (me != userId) return false
            val unsure = form.kind == AnswerKind.Reply && e.mayHaveWorked
            setAnswer(form.copy(problem = if (unsure) UNCONFIRMED else e.userMessage(), sending = false))
            // Perhaps it is there, from this try or an earlier one whose answer was lost: show it.
            if (unsure || (form.kind == AnswerKind.Reply && e.code == "CONFLICT")) load()
            return false
        }
    }

    /** Nothing is left to post once the review has its reply. */
    private fun closeAnswered() {
        val now = _state.value
        val form = now.answer?.takeIf { it.kind == AnswerKind.Reply && !it.sending } ?: return
        if (now.reviews.firstOrNull { it.id == form.reviewId }?.reply != null) setAnswer(null)
    }

    private fun setAnswer(form: AnswerForm?) {
        keep(form)
        _state.update { it.copy(answer = form) }
    }

    private fun keep(form: AnswerForm?) {
        saved[REVIEW] = form?.reviewId
        saved[KIND] = form?.kind?.name
        saved[TEXT] = form?.text
    }

    private fun restored(): AnswerForm? {
        val kind = AnswerKind.entries.firstOrNull { it.name == saved.get<String>(KIND) } ?: return null
        return AnswerForm(saved[REVIEW] ?: return null, kind, saved[TEXT] ?: "")
    }

    companion object {
        const val UNCONFIRMED = "We can't tell whether your reply was posted. If it isn't on the review, try again."
        private const val REVIEW = "answer.review"
        private const val KIND = "answer.kind"
        private const val TEXT = "answer.text"
    }
}
