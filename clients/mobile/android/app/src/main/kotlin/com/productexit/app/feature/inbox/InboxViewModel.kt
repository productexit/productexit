package com.productexit.app.feature.inbox

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.core.userId
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.userMessage
import java.time.Instant
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class InboxState(
    val conversations: Loadable<List<ConversationSummary>> = Loadable.Loading,
    val activity: Loadable<List<ActivityItem>> = Loadable.Loading,
    /** Where the next page of activity starts, or null at the end. */
    val cursor: String? = null,
    val loadingMore: Boolean = false,
    val moreError: String? = null,
    val marking: Boolean = false,
    /** Why everything couldn't be marked read. */
    val markProblem: String? = null,
)

/**
 * The inbox of [owner], and of nobody else.
 *
 * @param readThreads ids of conversations read on their own screen.
 */
class InboxViewModel(
    private val owner: String,
    private val messages: MessagesApi,
    private val notifications: ActivityApi,
    private val unread: UnreadCounts,
    private val session: SessionRepository,
    readThreads: Flow<String>,
) : ViewModel() {
    private val _state = MutableStateFlow(InboxState())
    val state: StateFlow<InboxState> = _state.asStateFlow()

    private var latestList = 0
    private var latestActivity = 0
    private val isTheirs get() = session.current?.user?.id == owner

    init {
        viewModelScope.launch { session.state.userId().collect { if (it != owner) _state.value = InboxState() } }
        viewModelScope.launch { readThreads.collect(::markedRead) }
    }

    fun refresh(activity: Boolean) {
        _state.update {
            if (activity) it.copy(activity = it.activity.refreshing()) else it.copy(conversations = it.conversations.refreshing())
        }
        viewModelScope.launch { load(activity) }
    }

    suspend fun load(activity: Boolean) = if (activity) loadActivity() else loadConversations()

    private suspend fun loadConversations() {
        if (!isTheirs) return
        val mine = ++latestList
        _state.update { it.copy(conversations = it.conversations.started()) }
        try {
            val list = messages.conversations()
            if (mine != latestList || !isTheirs) return
            _state.update { it.copy(conversations = Loadable.Loaded(list)) }
            unread.update(messages = list.count { it.unreadCount > 0 })
        } catch (e: ApiException) {
            if (mine == latestList && isTheirs) _state.update { it.copy(conversations = it.conversations.failed(e)) }
        }
    }

    private fun markedRead(id: String) {
        val list = (_state.value.conversations as? Loadable.Loaded) ?: return
        if (!isTheirs) return
        latestList++ // A list on its way is from before.
        val now = list.value.map { if (it.id == id) it.copy(unreadCount = 0) else it }
        _state.update { it.copy(conversations = list.copy(value = now, refreshing = false)) }
    }

    /** The first page again. Older pages already on screen stay below it. */
    private suspend fun loadActivity() = coroutineScope {
        if (!isTheirs) return@coroutineScope
        val mine = ++latestActivity
        _state.update { it.copy(activity = it.activity.started()) }
        val count = async {
            try {
                notifications.unreadCount()
            } catch (_: ApiException) {
                null
            }
        }
        try {
            val page = notifications.page()
            if (mine == latestActivity && isTheirs) {
                _state.update { now ->
                    val shown = (now.activity as? Loadable.Loaded)?.value.orEmpty()
                    val ids = page.notifications.map { it.id }.toSet()
                    // They join up only when the new page reaches one that was there.
                    val joins = page.nextCursor.isNotEmpty() && shown.any { it.id in ids }
                    val older = if (joins) shown.takeLastWhile { it.id !in ids } else emptyList()
                    now.copy(
                        activity = Loadable.Loaded(page.notifications + older),
                        cursor = if (older.isEmpty()) page.nextCursor.ifEmpty { null } else now.cursor,
                        moreError = null,
                    )
                }
            }
        } catch (e: ApiException) {
            if (mine == latestActivity && isTheirs) _state.update { it.copy(activity = it.activity.failed(e)) }
        }
        val fresh = count.await()
        if (fresh != null && mine == latestActivity && isTheirs) unread.update(activity = fresh)
    }

    fun loadMore() {
        viewModelScope.launch { loadMoreNow() }
    }

    internal suspend fun loadMoreNow() {
        val now = _state.value
        val cursor = now.cursor ?: return
        if (now.loadingMore || !isTheirs) return
        val mine = latestActivity
        _state.update { it.copy(loadingMore = true, moreError = null) }
        var page: ActivityPage? = null
        var problem: String? = null
        try {
            page = notifications.page(cursor)
        } catch (e: ApiException) {
            problem = e.userMessage()
        }
        // The list may have been read again meanwhile: its end asks again.
        val stale = mine != latestActivity || !isTheirs
        _state.update { state ->
            val list = state.activity as? Loadable.Loaded
            if (stale || list == null || page == null) return@update state.copy(loadingMore = false, moreError = problem.takeIf { !stale })
            val known = list.value.map { it.id }.toSet()
            state.copy(
                activity = list.copy(value = list.value + page.notifications.filter { it.id !in known }),
                cursor = page.nextCursor.ifEmpty { null },
                loadingMore = false,
            )
        }
    }

    /** Marks it read here at once, and then on the server. A failure is left to the next load: opening it matters more. */
    fun opened(item: ActivityItem) {
        if (item.isUnread && isTheirs) viewModelScope.launch { markRead(item) }
    }

    internal suspend fun markRead(item: ActivityItem) {
        latestActivity++
        markActivityRead { it.id == item.id }
        unread.update(activity = maxOf(0, unread.counts.value.activity - 1))
        try {
            notifications.markRead(item.id)
        } catch (_: ApiException) {
            return
        }
        unread.refresh()
    }

    fun markAllRead() {
        viewModelScope.launch { markAllReadNow() }
    }

    internal suspend fun markAllReadNow() {
        if (_state.value.marking || !isTheirs) return
        _state.update { it.copy(marking = true, markProblem = null) }
        val problem = try {
            notifications.markAllRead()
            null
        } catch (e: ApiException) {
            e.userMessage()
        }
        if (!isTheirs) return
        _state.update { it.copy(marking = false, markProblem = problem) }
        if (problem != null) return
        latestActivity++
        markActivityRead { true }
        unread.update(activity = 0)
    }

    private fun markActivityRead(which: (ActivityItem) -> Boolean) = _state.update { now ->
        val list = now.activity as? Loadable.Loaded ?: return@update now
        val time = Instant.now()
        now.copy(activity = list.copy(value = list.value.map { if (it.isUnread && which(it)) it.copy(readAt = time) else it }, refreshing = false))
    }
}

private fun <T> Loadable<T>.started(): Loadable<T> = if (this is Loadable.Failed) Loadable.Loading else this

private fun <T> Loadable<T>.refreshing(): Loadable<T> = if (this is Loadable.Loaded) copy(refreshing = true) else this

private fun <T> Loadable<T>.failed(e: ApiException): Loadable<T> =
    if (this is Loadable.Loaded) copy(refreshing = false, refreshError = e.userMessage()) else Loadable.Failed(e.userMessage())
