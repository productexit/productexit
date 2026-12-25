package com.productexit.app.feature.browse

import com.productexit.app.core.net.ApiException
import com.productexit.app.feature.common.userMessage
import com.productexit.app.model.ListingPage
import com.productexit.app.model.ListingSummary
import java.text.NumberFormat
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class SearchState(
    /** Null until a first page arrives, and after a search for something else failed. */
    val listings: List<ListingSummary>? = null,
    /** What was asked for, and what was sent for it: its next pages ask the same, the currency included. */
    val shown: ListingFilter? = null,
    val sent: ListingFilter? = null,
    val total: Int = 0,
    val nextOffset: Int? = null,
    /** The first page is loading. Any [listings] are from before. */
    val loading: Boolean = true,
    /** The person pulled to refresh. */
    val refreshing: Boolean = false,
    val error: String? = null,
    val loadingMore: Boolean = false,
    val moreError: String? = null,
) {
    /** "12 listings", with "for “crm”" when there is text. */
    val summary: String?
        get() {
            if (listings == null || shown == null) return null
            val count = if (total == 1) "1 listing" else "${NumberFormat.getIntegerInstance().format(total)} listings"
            return if (shown.text.isEmpty()) count else "$count for “${shown.text}”"
        }

    /** What the prices on screen were converted to, and price bounds read in. */
    val currency: String? get() = sent?.currency
}

/**
 * Searches the marketplace a page at a time. The newest search wins. Typing waits for a pause; any
 * other change searches at once. Use it on one thread, the one [scope] runs on.
 */
class ListingSearch(private val scope: CoroutineScope, private val source: ListingSource) {
    private val _state = MutableStateFlow(SearchState())
    val state: StateFlow<SearchState> = _state.asStateFlow()

    private var wanted: ListingFilter? = null
    private var firstPage: Job? = null
    private var morePage: Job? = null

    /** Shows the listings matching [filter]. Asks nothing when they are already on screen. */
    fun show(filter: ListingFilter) {
        val next = filter.normalized()
        val before = wanted
        if (next == before) return
        wanted = next
        if (next == _state.value.shown) {
            // Back to what is on screen: forget the search that was replaced.
            firstPage?.cancel()
            _state.update { it.copy(loading = false, refreshing = false, error = null) }
            return
        }
        load(wait = before != null && next.text.isNotEmpty() && before.copy(text = next.text) == next)
    }

    fun retry() = load()

    fun refresh() = load(refreshing = true)

    /** For the first search, and when somebody else is looking: what the last person saw goes. Pro buyers see more. */
    fun startAfresh(filter: ListingFilter) {
        _state.value = SearchState()
        wanted = filter.normalized()
        load()
    }

    fun loadMore() {
        val now = _state.value
        val offset = now.nextOffset ?: return
        val sent = now.sent ?: return
        if (now.loading || now.loadingMore) return
        _state.update { it.copy(loadingMore = true, moreError = null) }
        morePage = scope.launch {
            try {
                val page = source.page(sent, offset)
                _state.update {
                    it.copy(
                        // A listing published meanwhile shifts the pages, so one can come twice.
                        listings = (it.listings.orEmpty() + page.listings).distinctBy(ListingSummary::id),
                        total = page.total,
                        nextOffset = page.nextOffset(offset),
                        loadingMore = false,
                    )
                }
            } catch (e: ApiException) {
                _state.update { it.copy(loadingMore = false, moreError = e.userMessage()) }
            }
        }
    }

    private fun load(wait: Boolean = false, refreshing: Boolean = false) {
        val filter = wanted ?: return
        firstPage?.cancel()
        morePage?.cancel()
        _state.update { it.copy(loading = true, refreshing = refreshing, error = null, loadingMore = false, moreError = null) }
        firstPage = scope.launch {
            if (wait) delay(TYPING_PAUSE)
            try {
                val sent = if (filter.currency != null || filter.hasPriceBounds) filter else filter.pricedIn(source.currency())
                val page = source.page(sent, 0)
                _state.value = SearchState(
                    listings = page.listings.distinctBy(ListingSummary::id),
                    shown = filter,
                    sent = sent,
                    total = page.total,
                    nextOffset = page.nextOffset(0),
                    loading = false,
                )
            } catch (e: ApiException) {
                _state.update {
                    // Results for something else would be misleading.
                    val kept = if (it.shown == filter) it else SearchState()
                    kept.copy(loading = false, refreshing = false, error = e.userMessage())
                }
            }
        }
    }

    private fun ListingFilter.normalized() = copy(text = text.trim().takeCodePoints(MAX_TEXT))

    private fun ListingPage.nextOffset(offset: Int): Int? =
        (offset + listings.size).takeIf { listings.isNotEmpty() && it < total && it <= MAX_OFFSET }

    companion object {
        val TYPING_PAUSE = 350.milliseconds

        /** The longest text and the furthest page the server takes. */
        const val MAX_TEXT = 100
        private const val MAX_OFFSET = 10_000
    }
}
