package com.productexit.app.feature.saved

import com.productexit.app.core.SettingsRepository
import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.ErrorCode
import com.productexit.app.core.net.code
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.core.net.segment
import com.productexit.app.core.net.status
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.Watches
import com.productexit.app.feature.common.userMessage
import com.productexit.app.model.ListingSummary
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.async
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

/** Words for a refusal that needs a Pro membership: never a price, a link or a button (Google Play's payments policy). */
internal const val NEEDS_PRO = "This needs a Pro membership."

/** Where a watched listing stands, as the website labels it. Null while it is for sale. */
val ListingSummary.watchLabel: String?
    get() = when (status) {
        "published" -> null
        "under_offer" -> "Under offer"
        "ended" -> "Auction ended"
        "sold" -> "Sold"
        "withdrawn" -> "Withdrawn"
        else -> "No longer listed"
    }

/** No longer for sale for good: the card is dimmed. */
val ListingSummary.isGone: Boolean get() = status in setOf("sold", "withdrawn", "removed")

/** Why a heart went back. */
data class WatchProblem(val title: String, val message: String)

/**
 * The listings the signed-in person watches, and every heart in the app. A heart changes the moment it
 * is tapped, and goes back if the server refuses.
 *
 * @param scope runs on one thread, the main one in the app.
 * @param me who is signed in now.
 */
class Watchlist(
    private val scope: CoroutineScope,
    private val api: ApiClient,
    private val settings: SettingsRepository,
    private val clock: () -> Long,
    private val me: () -> String?,
) : Watches {
    private val list = PersonalList(scope, me, { api.get<Answer>("/api/v1/me/watchlist").listings }, ::loaded)
    val state: StateFlow<Loadable<List<ListingSummary>>> = list.state

    private val _ids = MutableStateFlow(emptySet<String>())
    override val ids: StateFlow<Set<String>> = _ids.asStateFlow()

    private val _problem = MutableStateFlow<WatchProblem?>(null)

    /** Why the last [tap] didn't work, until they have seen it. */
    val problem: StateFlow<WatchProblem?> = _problem.asStateFlow()

    /** What a tap asked for, until the server answers. */
    private val asked = mutableMapOf<String, Boolean>()

    /** What the server agreed to since the list was read. */
    private val agreed = mutableMapOf<String, Boolean>()
    private var loadedAt: Long? = null

    /** Somebody signed in or out: starts afresh, and reads their list for the hearts. */
    fun personChanged() {
        if (reset() && list.owner != null) list.load()
    }

    private fun reset(): Boolean {
        if (!list.personChanged()) return false
        asked.clear()
        agreed.clear()
        loadedAt = null
        _problem.value = null
        show()
        return true
    }

    fun load(refreshing: Boolean = false) {
        reset()
        list.load(refreshing)
    }

    fun loadIfStale() {
        reset()
        list.loadIfStale()
    }

    /** For the hearts on cards, on coming back to them: recovers from a failed load, and finds what was watched on the website. */
    fun freshen() {
        reset()
        val at = loadedAt
        if (at == null) list.loadIfStale() else if (clock() - at > KEEP_MS) list.load()
    }

    /** A heart was tapped. The answer doesn't need the screen it was on: [problem] says what went wrong. */
    fun tap(listingId: String, watching: Boolean) {
        scope.launch {
            val person = me()
            try {
                change(listingId, watching)
            } catch (e: ApiException) {
                if (person == null || me() != person) return@launch
                _problem.value = if (e.code == ErrorCode.MEMBERSHIP_REQUIRED) {
                    WatchProblem(NEEDS_PRO, e.userMessage().removePrefix(NEEDS_PRO).trim())
                } else {
                    WatchProblem(if (watching) "Couldn't watch this listing" else "Couldn't stop watching this listing", e.userMessage())
                }
            }
        }
    }

    fun clearProblem() {
        _problem.value = null
    }

    /** Goes on when the screen that asked goes away. A second tap while the first is on its way does nothing. */
    override suspend fun set(listingId: String, watching: Boolean) = scope.async { change(listingId, watching) }.await()

    private suspend fun change(listingId: String, watching: Boolean) {
        personChanged() // A tap that signed them in can come before the news of it.
        val owner = list.owner ?: throw ApiException.SignedOut()
        if (listingId in asked) return
        asked[listingId] = watching
        show()
        try {
            // Doing either twice does no harm.
            api.call(if (watching) "PUT" else "DELETE", "/api/v1/listings/${segment(listingId)}/watch")
            if (isStill(owner)) {
                agreed[listingId] = watching
                list.changed()
            }
        } catch (e: ApiException) {
            if (isStill(owner) && e.mayHaveWorked) {
                // Only the server knows now.
                list.changed()
                list.load()
            }
            throw if (e.code == ErrorCode.MEMBERSHIP_REQUIRED) overLimit(e) else e
        } finally {
            if (isStill(owner)) {
                asked -= listingId
                show()
            }
        }
    }

    private fun isStill(owner: String) = list.owner == owner && me() == owner

    /** The server's own words offer an upgrade, which the app must not. */
    private suspend fun overLimit(refusal: ApiException): ApiException {
        val limit = try {
            settings.get().freeWatchlistLimit
        } catch (_: ApiException) {
            null
        }
        val words = limit?.let { "The free plan watches up to $it listings. " }.orEmpty()
        return ApiException.Http(refusal.status ?: 403, ErrorCode.MEMBERSHIP_REQUIRED, "$NEEDS_PRO ${words}Remove one to watch another.")
    }

    private fun loaded() {
        agreed.clear()
        loadedAt = clock()
        show()
    }

    private fun show() {
        val marks = agreed + asked
        _ids.value = list.value.orEmpty().mapTo(mutableSetOf()) { it.id } + marks.filterValues { it }.keys - marks.filterValues { !it }.keys
    }

    @Serializable private class Answer(val listings: List<ListingSummary>)

    private companion object {
        const val KEEP_MS = 60_000L
    }
}
