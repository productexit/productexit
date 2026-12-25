package com.productexit.app.feature.browse

import com.productexit.app.core.net.ApiException
import com.productexit.app.model.AssetType
import java.text.NumberFormat
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class FilterSheetState(
    /** Null while the filters are closed. */
    val draft: FilterDraft? = null,
    /** What was applied when they opened, to tell whether anything would be lost. */
    val before: FilterDraft? = null,
    val assetTypes: List<AssetType> = emptyList(),
    val techStacks: List<String> = emptyList(),
    /** How many listings the draft matches. Null while counting, and when it can't be counted. */
    val count: Int? = null,
    val counting: Boolean = false,
) {
    val hasChanges: Boolean get() = draft != before

    /** "Show 12 results", or "Show results" until the count is in. */
    val showLabel: String
        get() = when (count) {
            null -> "Show results"
            1 -> "Show 1 result"
            else -> "Show ${NumberFormat.getIntegerInstance().format(count)} results"
        }

    /** The types to offer, as slugs: those there are, then any already chosen, so they can still be taken off. */
    val typeOptions: List<String> get() = (assetTypes.map { it.wire } + draft?.filter?.assetTypes.orEmpty()).distinct()
    val techOptions: List<String> get() = (techStacks + draft?.filter?.techStack.orEmpty()).distinct()
}

/** The filters while they are being chosen, and how many listings they match before they are applied. */
class FilterSheet(private val scope: CoroutineScope, private val source: ListingSource) {
    private val _state = MutableStateFlow(FilterSheetState())
    val state: StateFlow<FilterSheetState> = _state.asStateFlow()

    private var counting: Job? = null
    private var counted: ListingFilter? = null

    /** Loading the technologies, or done with it. Null after a failure. */
    private var stacks: Job? = null

    /** @param draft choices to go on with, from before the app was closed. */
    fun open(applied: ListingFilter, currency: String?, draft: FilterDraft? = null) {
        val before = FilterDraft.of(applied, currency)
        counted = null
        _state.update { it.copy(draft = draft ?: before, before = before, count = null, counting = false) }
        scope.launch {
            try {
                val types = source.assetTypes()
                _state.update { it.copy(assetTypes = types) }
            } catch (_: ApiException) {
                // What was offered before stays.
            }
        }
        recount()
    }

    fun change(edit: (FilterDraft) -> FilterDraft) {
        _state.update { it.copy(draft = it.draft?.let(edit)) }
        recount()
    }

    fun close() {
        counting?.cancel()
        _state.update { it.copy(draft = null, before = null, count = null, counting = false) }
    }

    /** Pro buyers' technologies include early-access listings'. */
    fun personChanged() {
        stacks?.cancel()
        stacks = null
        _state.update { it.copy(techStacks = emptyList()) }
        counted = null
        if (_state.value.draft != null) recount()
    }

    private fun recount() {
        loadStacks()
        val filter = _state.value.draft?.result
        if (filter != null && filter == counted && (_state.value.count != null || _state.value.counting)) return
        val typed = filter != null && counted?.let { onlyTyped(it, filter) } == true
        counting?.cancel()
        counted = filter
        _state.update { it.copy(count = null, counting = filter != null) }
        if (filter == null) return
        counting = scope.launch {
            if (typed) delay(ListingSearch.TYPING_PAUSE)
            val count = try {
                source.count(filter.pricedIn(source.currency()))
            } catch (_: ApiException) {
                null // "Show results" without a number still works.
            }
            _state.update { it.copy(count = count, counting = false) }
        }
    }

    /** Asked again with the next change after a failure: those already chosen are offered meanwhile. */
    private fun loadStacks() {
        if (_state.value.draft == null || stacks != null) return
        stacks = scope.launch {
            try {
                val found = source.techStacks()
                _state.update { it.copy(techStacks = found) }
            } catch (_: ApiException) {
                stacks = null
            }
        }
    }

    /** Only a typed field changed: wait for a pause. */
    private fun onlyTyped(old: ListingFilter, new: ListingFilter): Boolean = new == old.copy(
        minPrice = new.minPrice, maxPrice = new.maxPrice, currency = new.currency,
        maxChurn = new.maxChurn, minNrr = new.minNrr, minGrowth = new.minGrowth, minMargin = new.minMargin,
    )
}
