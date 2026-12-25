package com.productexit.app.feature.blocks

import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.core.net.status
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.feature.common.userMessage
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

/** Blocking or unblocking someone, in the words that ask first and tell how it went. */
enum class BlockChange(val verb: String, val explanation: String) {
    Block(
        "Block",
        "Neither of you will be able to message the other, or to make or counter an offer, bid, sign an NDA, ask questions or be " +
            "invited on the other's listings.\n\n" +
            "Open and completed deals between you go on, and pending offers can still be accepted, declined or withdrawn. " +
            "Old conversations stay readable.\n\n" +
            "We won't tell them. Blocking doesn't report them to us.",
    ),
    Unblock("Unblock", "You'll be able to contact each other again, unless they have blocked you. We won't tell them.");

    fun question(name: String) = "$verb $name?"

    fun done(name: String) = if (this == Block) "$name is blocked." else "$name is unblocked."

    /** Without a full stop, for a title. */
    fun failed(name: String, mayHaveWorked: Boolean) = when (this) {
        Block -> if (mayHaveWorked) "$name may not be blocked" else "$name isn't blocked"
        Unblock -> if (mayHaveWorked) "$name may still be blocked" else "$name is still blocked"
    }
}

/** What is asked, about whom, and of whom. Fixed when the question opens, since the screen may refresh under it. */
data class BlockQuestion(val change: BlockChange, val userId: String, val name: String, val askedId: String?)

data class BlockProblem(val title: String, val message: String)

data class BlockingState(
    val question: BlockQuestion? = null,
    val working: Boolean = false,
    val problem: BlockProblem? = null,
)

/** Asks, then blocks or unblocks one person. A screen's ViewModel holds one, and [BlockMenu] or [BlockDialogs] shows it. */
class Blocking(private val blocks: BlocksRepository, private val session: SessionRepository) {
    private val _state = MutableStateFlow(BlockingState())
    val state: StateFlow<BlockingState> = _state.asStateFlow()

    private val me: String? get() = session.current?.user?.id

    fun ask(change: BlockChange, userId: String, name: String) =
        _state.update { if (it.working) it else it.copy(question = BlockQuestion(change, userId, name, me), problem = null) }

    fun dismiss() = _state.update { it.copy(question = null, problem = null) }

    /**
     * They said yes.
     * @return whether the server agreed, and the person asked is still the one signed in.
     */
    suspend fun confirm(): Boolean {
        val question = _state.value.question ?: return false
        if (_state.value.working) return false
        _state.value = BlockingState(working = true)
        var problem: BlockProblem? = null
        try {
            if (question.askedId == null || me != question.askedId) throw ApiException.SignedOut()
            when (question.change) {
                BlockChange.Block -> blocks.block(question.userId)
                BlockChange.Unblock -> blocks.unblock(question.userId)
            }
            return me == question.askedId
        } catch (e: ApiException) {
            val now = me
            // Not the next person's problem.
            if (now != null && now != question.askedId) return false
            val ended = now == null || e.status == 401
            problem = BlockProblem(
                question.change.failed(question.name, !ended && e.mayHaveWorked),
                if (ended) "You've been signed out. Log in, then try again." else e.userMessage(),
            )
            return false
        } finally {
            _state.value = BlockingState(problem = problem)
        }
    }
}
