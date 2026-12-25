package com.productexit.app.feature.blocks

import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.InstantSerializer
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.core.net.segment
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.core.userId
import com.productexit.app.feature.common.Blocks
import java.time.Instant
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.serialization.Serializable

/** Someone the signed-in person has blocked. */
@Serializable
data class BlockedPerson(
    val userId: String,
    val displayName: String,
    /** Empty when there is no photo. */
    val avatarUrl: String = "",
    @Serializable(with = InstantSerializer::class) val createdAt: Instant,
)

@Serializable
private class BlockList(val blocks: List<BlockedPerson>)

/** Who the signed-in person has blocked, kept for every screen. The server never says who has blocked them. */
class BlocksRepository(private val api: ApiClient, private val session: SessionRepository) : Blocks {
    /** @param ids null until the server has said. */
    private data class Known(val owner: String? = null, val ids: Set<String>? = null)

    private val known = MutableStateFlow(Known())

    /** Goes up with every list asked for and every change. */
    private var latest = 0

    /** The newest list or change that counts. An answer to an older one is dropped. */
    private var settled = 0

    private val me: String? get() = session.current?.user?.id

    /** Who the signed-in person is known to have blocked, or null until that is known. */
    val ids: Flow<Set<String>?> = combine(known, session.state.userId()) { known, user -> known.ids.takeIf { user != null && known.owner == user } }
        .distinctUntilChanged()

    /** Newest first. Null when a change, a newer answer or another person overtook it. */
    suspend fun list(): List<BlockedPerson>? {
        val owner = me ?: throw ApiException.SignedOut()
        val mine = synchronized(this) { ++latest }
        val people = api.get<BlockList>("/api/v1/me/blocks").blocks
        synchronized(this) {
            if (mine <= settled || me != owner) return null
            settled = mine
            known.value = Known(owner, people.map { it.userId }.toSet())
        }
        return people
    }

    /** False when it can't be found out: the server refuses what a block stops anyway. */
    override suspend fun isBlocked(userId: String): Boolean {
        val owner = me ?: return false
        if (known.value.let { it.owner != owner || it.ids == null }) {
            try {
                list()
            } catch (_: ApiException) {
                return false
            }
        }
        return known.value.let { it.owner == owner && userId in it.ids.orEmpty() }
    }

    override suspend fun block(userId: String) = change("PUT", userId)

    override suspend fun unblock(userId: String) = change("DELETE", userId)

    /** What another answer of the server said, such as a conversation's `blockedByMe`. */
    fun learned(userId: String, blocked: Boolean): Unit = synchronized(this) {
        val now = known.value
        val ids = now.ids ?: return
        if (now.owner == me && (userId in ids) != blocked) settle(now.owner, userId, blocked)
    }

    private suspend fun change(method: String, userId: String) {
        val owner = me ?: throw ApiException.SignedOut()
        try {
            api.call(method, "/api/v1/me/blocks/${segment(userId)}")
        } catch (e: ApiException) {
            // It may have been done: ask again next time.
            if (e.mayHaveWorked) synchronized(this) { known.value = Known() }
            throw e
        }
        synchronized(this) { if (me == owner) settle(owner, userId, method == "PUT") }
    }

    /** Drops the answers of every list on its way, which may be from before this. */
    private fun settle(owner: String?, userId: String, blocked: Boolean) {
        settled = ++latest
        val ids = known.value.takeIf { it.owner == owner }?.ids ?: return
        known.value = Known(owner, if (blocked) ids + userId else ids - userId)
    }
}
