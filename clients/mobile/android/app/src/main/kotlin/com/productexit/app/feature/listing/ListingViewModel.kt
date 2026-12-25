package com.productexit.app.feature.listing

import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.ErrorCode
import com.productexit.app.core.net.code
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.Watches
import com.productexit.app.feature.common.userMessage
import com.productexit.app.ui.ListingRef
import java.io.File
import java.time.Duration
import java.time.Instant
import java.util.Collections
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.update

/** The listings opened since the app started. Each counts as one visit, as the website counts one per tab. */
class Visits {
    private val seen: MutableSet<String> = Collections.synchronizedSet(mutableSetOf())

    /** Runs [load], saying whether it is the visit that counts. One that failed leaves the next to count. */
    suspend fun <T> visit(shortId: String, load: suspend (counted: Boolean) -> T): T {
        val counted = seen.add(shortId)
        return try {
            load(counted)
        } catch (e: ApiException) {
            if (counted) seen -= shortId
            throw e
        }
    }
}

/** A file saved for another app to show, or to be sent. */
data class ReadyFile(val file: File, val contentType: String)

data class ExportState(val working: Boolean = false, val problem: String? = null, val ready: ReadyFile? = null)

/** A listing's own page. Works signed out; who is signed in changes what it says they can do. */
class ListingViewModel(
    private val ref: ListingRef,
    private val api: ListingApi,
    private val watches: Watches,
    visits: Visits,
    person: Flow<String?>,
    /** The currency prices are shown in. */
    currency: Flow<String?>,
    private val save: suspend (name: String, bytes: ByteArray) -> File,
) : PersonalViewModel(person) {
    /** Counts what the heart was asked, so an older read of the listing doesn't turn it back. */
    private var taps = 0
    private val tapped = MutableStateFlow<Boolean?>(null)

    private val listing = Loader(::act) {
        val before = taps
        visits.visit(ref.shortId) { counted -> api.load(ref, counted) }.also { if (taps == before) tapped.value = null }
    }
    val page: StateFlow<Loadable<ListingDetail>> = listing.state

    /** What they last asked of the heart, until the listing says it itself. */
    val watching: StateFlow<Boolean?> = tapped.asStateFlow()
    private val _notice = MutableStateFlow<String?>(null)

    /** Why the heart went back. */
    val notice: StateFlow<String?> = _notice.asStateFlow()
    private val _export = MutableStateFlow(ExportState())
    val export: StateFlow<ExportState> = _export.asStateFlow()

    private val dataRoom = Loader(::act) { listing.value?.let { api.dataRoom(it.id) } }

    /** What the seller shares with them. Gone, or null, when there is nothing. */
    val room: StateFlow<Loadable<DataRoom?>> = dataRoom.state

    private val currencies = currency

    init {
        follow()
    }

    override fun reset(userId: String?) {
        taps++
        tapped.value = null
        _notice.value = null
        _export.value = ExportState()
        dataRoom.reset()
        listing.reset()
        act { read() }
        act { currencies.drop(1).collect { read() } }
    }

    private suspend fun read() {
        val fresh = listing.readNow() ?: return
        // The room is for a signed-in visitor who isn't the seller, and has nothing for most.
        if (fresh.viewer?.isSeller == false) dataRoom.readNow()
    }

    /** @param pulled the person pulled the page, or tapped Try again */
    fun refresh(pulled: Boolean = false) {
        if (pulled) listing.refreshing()
        act { read() }
    }

    fun setWatching(on: Boolean) {
        val id = listing.value?.id ?: return
        val mine = ++taps
        tapped.value = on
        _notice.value = null
        act {
            try {
                watches.set(id, on)
            } catch (e: ApiException) {
                if (mine != taps) return@act
                tapped.value = null
                _notice.value = e.userMessage()
            }
        }
    }

    /** Runs while the page is on screen. */
    suspend fun followAuction(now: () -> Instant = Instant::now) = followAuction({ listing.value }, now) { listing.readNow() }

    /** Every month of the figures, as a file. */
    fun exportFigures() {
        val shown = listing.value ?: return
        if (_export.value.working) return
        _export.value = ExportState(working = true)
        act {
            _export.value = try {
                val name = "${shown.path.substringAfterLast('/').ifEmpty { "listing" }}-metrics.csv"
                ExportState(ready = ReadyFile(save(name, api.metricsCsv(shown.id)), "text/csv"))
            } catch (e: ApiException) {
                ExportState(problem = if (e.code == ErrorCode.MEMBERSHIP_REQUIRED) "This needs a Pro membership." else e.userMessage())
            }
        }
    }

    fun exportShown() = _export.update { it.copy(ready = null) }

    companion object {
        /** @param message the server's */
        fun missingText(message: String): String {
            val said = message.trim().trimEnd('.')
            val plain = "It may have been sold or taken down."
            return if (said.isEmpty() || said.equals("Listing not found", ignoreCase = true)) plain else "$said. $plain"
        }
    }
}

/**
 * Reads the listing again every 15 seconds while the server says the auction is open, and once as soon as this phone's
 * clock reaches its end, so a bid that moved the end on is seen. Returns when the auction is closed.
 */
suspend fun followAuction(listing: () -> ListingDetail?, now: () -> Instant, read: suspend () -> Unit) {
    while (listing()?.takesBids == true) {
        val left = listing()?.auction?.endsAt?.let { Duration.between(now(), it).toMillis() } ?: Long.MAX_VALUE
        // A millisecond later, so the clock is past the end and not just short of it.
        delay((if (left in 0 until POLL_MILLIS) left + 1 else POLL_MILLIS).milliseconds)
        read()
    }
}

private const val POLL_MILLIS = 15_000L
