package com.productexit.app.feature.browse

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.net.ApiException
import com.productexit.app.feature.common.userMessage
import com.productexit.app.model.ListingPage
import com.productexit.app.model.ListingSummary
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class BrowseUiState(
    val query: String = "",
    /** Null until a first page arrives. */
    val listings: List<ListingSummary>? = null,
    val total: Int = 0,
    val nextOffset: Int? = null,
    /** The first page is loading. Any [listings] are from before. */
    val loading: Boolean = true,
    /** The person pulled to refresh. */
    val refreshing: Boolean = false,
    val error: String? = null,
    val loadingMore: Boolean = false,
    val moreError: String? = null,
)

/** @param userId who is signed in, or null. The results depend on it, so a change reloads them. */
class BrowseViewModel(private val listings: ListingSource, userId: Flow<String?>) : ViewModel() {
    private val _state = MutableStateFlow(BrowseUiState())
    val state: StateFlow<BrowseUiState> = _state.asStateFlow()

    private var firstPage: Job? = null
    private var morePage: Job? = null

    init {
        load()
        viewModelScope.launch { userId.distinctUntilChanged().drop(1).collect { load() } }
    }

    fun setQuery(query: String) {
        if (query == _state.value.query) return
        val sameSearch = query.trim() == _state.value.query.trim()
        _state.update { it.copy(query = query) }
        if (!sameSearch) load(wait = true)
    }

    fun retry() = load()

    fun refresh() = load(refreshing = true)

    fun loadMore() {
        val now = _state.value
        val offset = now.nextOffset ?: return
        if (now.loading || now.loadingMore) return
        _state.update { it.copy(loadingMore = true, moreError = null) }
        morePage = viewModelScope.launch {
            try {
                val page = listings.search(now.query, offset)
                _state.update {
                    it.copy(
                        // A listing published meanwhile shifts the pages, so one can come twice.
                        listings = (it.listings.orEmpty() + page.listings).distinctBy(ListingSummary::id),
                        total = page.total,
                        nextOffset = page.nextOffset(),
                        loadingMore = false,
                    )
                }
            } catch (e: ApiException) {
                _state.update { it.copy(loadingMore = false, moreError = e.userMessage()) }
            }
        }
    }

    private fun load(wait: Boolean = false, refreshing: Boolean = false) {
        firstPage?.cancel()
        morePage?.cancel()
        _state.update {
            it.copy(loading = true, refreshing = refreshing, error = null, loadingMore = false, moreError = null)
        }
        firstPage = viewModelScope.launch {
            if (wait) delay(TYPING_PAUSE)
            try {
                val page = listings.search(_state.value.query, 0)
                _state.update {
                    it.copy(
                        listings = page.listings.distinctBy(ListingSummary::id),
                        total = page.total,
                        nextOffset = page.nextOffset(),
                        loading = false,
                        refreshing = false,
                    )
                }
            } catch (e: ApiException) {
                _state.update { it.copy(loading = false, refreshing = false, error = e.userMessage()) }
            }
        }
    }

    private fun ListingPage.nextOffset(): Int? =
        (offset + listings.size).takeIf { listings.isNotEmpty() && it < total && it <= MAX_OFFSET }

    private companion object {
        val TYPING_PAUSE = 350.milliseconds

        /** The furthest the server pages. */
        const val MAX_OFFSET = 10_000
    }
}
