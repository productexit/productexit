package com.productexit.app.feature.common

import kotlinx.coroutines.flow.StateFlow

/** The hearts on listings, wherever they show. `feature/saved` owns them. */
interface Watches {
    /** Ids of the listings the signed-in person watches. Empty when signed out. */
    val ids: StateFlow<Set<String>>

    /** Watches or unwatches, at once on screen. Throws an `ApiException`, with the heart back as it was. */
    suspend fun set(listingId: String, watching: Boolean)
}

/** The Inbox tab's badge. `feature/inbox` owns it. */
interface Unread {
    val count: StateFlow<Int>

    /** Asks the server again, such as after reading a thread. */
    fun refresh()
}

/** Who the signed-in person blocked. `feature/blocks` owns it. */
interface Blocks {
    suspend fun isBlocked(userId: String): Boolean
    suspend fun block(userId: String)
    suspend fun unblock(userId: String)
}
