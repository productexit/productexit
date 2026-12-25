package com.productexit.app.core.session

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch

/** A question on screen: a fresh two-factor code from [userId]. */
class StepUpQuestion internal constructor(val userId: String) {
    internal val answer = CompletableDeferred<Boolean>()
    internal var waiting = 0

    /** The server took a code, or the person closed the question. */
    fun close(confirmed: Boolean) {
        answer.complete(confirmed)
    }
}

/**
 * Asks for a fresh second factor on behalf of every request at once. The question
 * closes without an answer when somebody else is signed in, or when every request
 * that waited for it was cancelled. The root of the UI shows [question].
 */
class StepUpGate(private val session: SessionRepository) {
    private val _question = MutableStateFlow<StepUpQuestion?>(null)
    val question: StateFlow<StepUpQuestion?> = _question.asStateFlow()

    /** Whether there is a screen to ask on. */
    internal val isWatched: Boolean get() = _question.subscriptionCount.value > 0

    /** False when nobody confirmed, there is no screen to ask on, or [userId] isn't signed in any more. */
    suspend fun confirm(userId: String): Boolean = coroutineScope {
        if (session.current?.user?.id != userId || !isWatched) return@coroutineScope false
        val mine = synchronized(this@StepUpGate) {
            val open = _question.value?.takeIf { it.userId == userId && it.answer.isActive }
            (open ?: StepUpQuestion(userId).also {
                _question.value?.close(confirmed = false)
                _question.value = it
            }).also { it.waiting++ }
        }
        val watcher = launch {
            session.state.first { it !is SessionState.SignedIn || it.user.id != userId }
            mine.close(confirmed = false)
        }
        try {
            mine.answer.await()
        } finally {
            watcher.cancel()
            synchronized(this@StepUpGate) {
                mine.waiting--
                if (mine.waiting == 0) {
                    mine.close(confirmed = false)
                    if (_question.value === mine) _question.value = null
                }
            }
        }
    }
}
