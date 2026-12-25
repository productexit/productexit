package com.productexit.app.feature.pages

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.net.ApiException
import com.productexit.app.feature.common.Loadable
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class SoldState(
    val sales: Loadable<List<SoldSale>> = Loadable.Loading,
    val aggregates: Loadable<SoldAggregates> = Loadable.Loading,
    /** Empty when there are none or they couldn't load: the screen does without them. */
    val stories: List<SuccessStory> = emptyList(),
    /** Null for every category. */
    val category: String? = null,
    val refreshing: Boolean = false,
) {
    private val known: SoldAggregates? get() = (aggregates as? Loadable.Loaded)?.value

    /** No public sale anywhere yet: one message instead of an empty table and an empty list. */
    val isNothingSold: Boolean get() = known?.withSales?.isEmpty() == true && stories.isEmpty()

    val categoryLabel: String? get() = category?.let { chosen -> known?.categories?.firstOrNull { it.category == chosen }?.label ?: chosen }
}

/** Sales in a category or all of them, the category medians, and the success stories. */
class SoldViewModel(private val api: SoldApi) : ViewModel() {
    private val _state = MutableStateFlow(SoldState())
    val state: StateFlow<SoldState> = _state.asStateFlow()

    /** Goes up with every load of the sales: only the newest answer is shown. */
    private var latest = 0

    init {
        viewModelScope.launch { load() }
    }

    /** Try again, and pull to refresh. */
    fun refresh() {
        if (_state.value.refreshing) return
        viewModelScope.launch {
            _state.update { it.copy(refreshing = true) }
            load()
            _state.update { it.copy(refreshing = false) }
        }
    }

    fun choose(category: String?) {
        viewModelScope.launch { show(category) }
    }

    suspend fun load() = coroutineScope {
        launch { loadSales() }
        launch { loadAggregates() }
        launch { loadStories() }
        Unit
    }

    /** An answer for the category chosen before is dropped. */
    suspend fun show(category: String?) {
        if (category == _state.value.category) return
        _state.update { it.copy(category = category, sales = Loadable.Loading) }
        loadSales()
    }

    private suspend fun loadSales() {
        val mine = ++latest
        _state.update { it.copy(sales = it.sales.loading()) }
        try {
            val sales = api.sales(_state.value.category)
            if (mine == latest) _state.update { it.copy(sales = Loadable.Loaded(sales)) }
        } catch (e: ApiException) {
            if (mine == latest) _state.update { it.copy(sales = it.sales.failed(e)) }
        }
    }

    private suspend fun loadAggregates() {
        _state.update { it.copy(aggregates = it.aggregates.loading()) }
        try {
            val aggregates = api.aggregates()
            _state.update { it.copy(aggregates = Loadable.Loaded(aggregates)) }
        } catch (e: ApiException) {
            _state.update { it.copy(aggregates = it.aggregates.failed(e)) }
        }
    }

    private suspend fun loadStories() {
        try {
            val stories = api.stories()
            _state.update { it.copy(stories = stories) }
        } catch (_: ApiException) {
            // The page is complete without them.
        }
    }
}
