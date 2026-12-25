package com.productexit.app.feature.inbox

import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.core.userId
import com.productexit.app.feature.common.Unread
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch

/**
 * The badges: conversations with unread messages, and unread activity. It follows whoever is signed in, and asks
 * again every [every] while the app is in front.
 */
class UnreadCounts(
    private val api: ApiClient,
    private val session: SessionRepository,
    private val scope: CoroutineScope,
    foreground: Flow<Boolean>,
    every: Duration = 30.seconds,
) : Unread {
    data class Counts(val messages: Int = 0, val activity: Int = 0) {
        /**
         * The larger one. A message is both an unread conversation and its notification, so it counts once, and it is
         * never 0 while a conversation is unread.
         */
        val inbox: Int get() = maxOf(messages, activity)
    }

    private class Known(val owner: String?, val counts: Counts)

    private val known = MutableStateFlow(Known(null, Counts()))
    private var latest = 0

    /** The newest answer that counts. An older one is dropped. */
    private var settled = 0
    private val me get() = session.current?.user?.id

    val counts: StateFlow<Counts> = combine(known, session.state.userId()) { known, user -> if (user != null && known.owner == user) known.counts else Counts() }
        .stateIn(scope, SharingStarted.Eagerly, Counts())

    override val count: StateFlow<Int> = counts.map { it.inbox }.stateIn(scope, SharingStarted.Eagerly, 0)

    init {
        scope.launch {
            combine(session.state.userId(), foreground) { user, inFront -> (user != null && inFront) to user }.collectLatest { (inFront) ->
                while (inFront) {
                    load()
                    delay(every)
                }
            }
        }
    }

    override fun refresh() {
        scope.launch { load() }
    }

    /** A failure keeps the last count. An answer for someone who has left is dropped. */
    suspend fun load() = coroutineScope {
        val user = me ?: return@coroutineScope
        val mine = synchronized(known) { ++latest }
        val messages = async { quietly { MessagesApi(api).unreadCount() } }
        val activity = async { quietly { ActivityApi(api).unreadCount() } }
        set(user, mine, messages.await(), activity.await())
    }

    /** What a screen that has just loaded knows better. */
    fun update(messages: Int? = null, activity: Int? = null) {
        val user = me ?: return
        set(user, synchronized(known) { ++latest }, messages, activity)
    }

    private fun set(user: String, ticket: Int, messages: Int?, activity: Int?) = synchronized(known) {
        if (ticket <= settled || me != user) return@synchronized
        settled = ticket
        val last = known.value.takeIf { it.owner == user }?.counts ?: Counts()
        known.value = Known(user, Counts(messages ?: last.messages, activity ?: last.activity))
    }

    private suspend fun quietly(ask: suspend () -> Int): Int? = try {
        ask()
    } catch (_: ApiException) {
        null
    }
}
