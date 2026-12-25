package com.productexit.app.feature.browse

import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.WireJson
import com.productexit.app.core.net.isGone
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.userMessage
import com.productexit.app.model.ListingSummary
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch
import kotlinx.serialization.SerializationException

/** Loads one thing, and keeps it when a later load fails. */
class Loader<T>(private val scope: CoroutineScope, private val fetch: suspend () -> T) {
    private val _state = MutableStateFlow<Loadable<T>>(Loadable.Loading)
    val state: StateFlow<Loadable<T>> = _state.asStateFlow()
    private var job: Job? = null

    fun load() {
        job?.cancel()
        if (_state.value is Loadable.Failed) _state.value = Loadable.Loading
        job = scope.launch {
            _state.value = try {
                Loadable.Loaded(fetch())
            } catch (e: ApiException) {
                val old = _state.value
                if (old is Loadable.Loaded && !e.isGone) old.copy(refreshError = e.userMessage()) else Loadable.Failed(e.userMessage(), e.isGone)
            }
        }
    }
}

val <T> Loadable<T>.valueOrNull: T? get() = (this as? Loadable.Loaded)?.value

data class BrowseUiState(
    val filter: ListingFilter = ListingFilter(),
    val search: SearchState = SearchState(),
    val categories: Loadable<List<CategoryPage>> = Loadable.Loading,
    val featured: List<ListingSummary> = emptyList(),
) {
    fun categoryName(slug: String): String =
        categories.valueOrNull?.firstOrNull { it.category == slug }?.label ?: nameFromSlug(slug)

    /** The button that saves this search, once something narrows it, or while nothing at all is for sale. Null for none. */
    val saveOffer: String?
        get() = when {
            filter.isFiltered -> "Save this search"
            search.listings?.isEmpty() == true && search.shown?.isFiltered == false -> "Get listing alerts"
            else -> null
        }
}

/**
 * @param person who is signed in, or null. The results depend on it, so a change reloads them.
 * @param currency what prices are shown in: a change converts them again.
 */
class BrowseViewModel(
    source: ListingSource,
    person: Flow<String?>,
    currency: Flow<String?>,
    private val saved: SavedStateHandle = SavedStateHandle(),
) : ViewModel() {
    private val search = ListingSearch(viewModelScope, source)
    private val categories = Loader(viewModelScope) { source.categories() }
    private val featured = Loader(viewModelScope) { source.featured() }
    private val _filter = MutableStateFlow(restore<ListingFilter>(FILTER) ?: ListingFilter())

    /** Apart from [state], so that the search field never shows a letter late. */
    val filter: StateFlow<ListingFilter> = _filter.asStateFlow()
    val filters = FilterSheet(viewModelScope, source)

    val state: StateFlow<BrowseUiState> =
        combine(filter, search.state, categories.state, featured.state) { filter, search, categories, featured ->
            BrowseUiState(filter, search, categories, featured.valueOrNull.orEmpty())
        }.stateIn(viewModelScope, SharingStarted.Eagerly, BrowseUiState(filter.value))

    init {
        viewModelScope.launch {
            person.distinctUntilChanged().collect { now ->
                // Whoever was signed in last may have signed out since.
                val last = saved.get<String>(PERSON)
                if (now != null && last != null && now != last) {
                    // What the last person was looking for isn't this one's to see.
                    filters.close()
                    apply(ListingFilter())
                }
                if (now != null) saved[PERSON] = now
                search.startAfresh(filter.value)
                filters.personChanged()
            }
        }
        viewModelScope.launch { currency.distinctUntilChanged().drop(1).collect { search.refresh() } }
        categories.load()
        featured.load()
        restore<FilterDraft>(DRAFT)?.let { filters.open(filter.value, it.currency, it) }
        viewModelScope.launch { filters.state.collect { keep(DRAFT, it.draft) } }
    }

    fun setQuery(text: String) = set(filter.value.copy(text = text.take(ListingSearch.MAX_TEXT)))

    fun set(new: ListingFilter) {
        apply(new)
        search.show(new)
    }

    fun openFilters() {
        if (categories.state.value is Loadable.Failed) categories.load()
        filters.open(filter.value, search.state.value.currency)
    }

    /** Applies the choices. False while a field is wrong: the filters stay open. */
    fun applyFilters(): Boolean {
        val chosen = filters.state.value.draft?.result ?: return false
        // The text may have changed since they opened.
        set(chosen.copy(text = filter.value.text))
        filters.close()
        return true
    }

    /** Runs a saved search. */
    fun open(new: ListingFilter) {
        filters.close()
        set(new)
    }

    fun loadCategories() = categories.load()

    fun retry() = search.retry()

    fun refresh() {
        search.refresh()
        categories.load()
        featured.load()
    }

    fun loadMore() = search.loadMore()

    private fun apply(new: ListingFilter) {
        _filter.value = new
        keep(FILTER, new)
    }

    private inline fun <reified T> keep(key: String, value: T?) {
        saved[key] = value?.let { WireJson.encodeToString(it) }
    }

    private inline fun <reified T> restore(key: String): T? = try {
        saved.get<String>(key)?.let { WireJson.decodeFromString<T>(it) }
    } catch (_: SerializationException) {
        null // From an older version of the app.
    }

    private companion object {
        const val FILTER = "filter"
        const val DRAFT = "draft"
        const val PERSON = "person"
    }
}

data class CategoryUiState(
    val page: Loadable<CategoryPage> = Loadable.Loading,
    val search: SearchState = SearchState(),
    val featured: List<ListingSummary> = emptyList(),
)

/** A category's own page: its intro, its featured strip and its listings. */
class CategoryViewModel(val slug: String, source: ListingSource, person: Flow<String?>, currency: Flow<String?>) : ViewModel() {
    private val search = ListingSearch(viewModelScope, source)
    private val page = Loader(viewModelScope) { source.category(slug) }
    private val featured = Loader(viewModelScope) { source.featured(slug) }

    val state: StateFlow<CategoryUiState> = combine(page.state, search.state, featured.state) { page, search, featured ->
        CategoryUiState(page, search, featured.valueOrNull.orEmpty())
    }.stateIn(viewModelScope, SharingStarted.Eagerly, CategoryUiState())

    init {
        viewModelScope.launch {
            person.distinctUntilChanged().collect { search.startAfresh(filter) }
        }
        viewModelScope.launch { currency.distinctUntilChanged().drop(1).collect { search.refresh() } }
        page.load()
        featured.load()
    }

    val filter: ListingFilter get() = ListingFilter(categories = listOf(slug))

    fun loadPage() = page.load()

    fun retry() = search.retry()

    fun refresh() {
        search.refresh()
        page.load()
        featured.load()
    }

    fun loadMore() = search.loadMore()

    companion object {
        /** "this category" for Other, whose name reads badly in a sentence. */
        fun nameInText(slug: String, label: String): String = if (slug == "other" || label.isEmpty()) "this category" else label

        /** The button that saves the category as a search. Always there. */
        fun saveOffer(slug: String, label: String, isEmpty: Boolean): String =
            if (isEmpty) "Alert me about ${nameInText(slug, label)}" else "Save this search"
    }
}
