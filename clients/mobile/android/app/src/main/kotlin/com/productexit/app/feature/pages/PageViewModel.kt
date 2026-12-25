package com.productexit.app.feature.pages

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.isGone
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.userMessage
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/** What this state becomes while it is read again. */
fun <T> Loadable<T>.loading(): Loadable<T> = if (this is Loadable.Loaded) copy(refreshing = true) else Loadable.Loading

/**
 * What it becomes when that failed: what was there stays, unless the page itself is gone.
 * @param gone what to say then.
 */
fun <T> Loadable<T>.failed(e: ApiException, gone: String? = null): Loadable<T> = when {
    gone != null && e.isGone -> Loadable.Failed(gone, gone = true)
    this is Loadable.Loaded -> copy(refreshing = false, refreshError = e.userMessage())
    else -> Loadable.Failed(e.userMessage())
}

/** A public page that loads one thing. */
class PageViewModel<T>(private val gone: String? = null, private val fetch: suspend () -> T) : ViewModel() {
    private val _state = MutableStateFlow<Loadable<T>>(Loadable.Loading)
    val state: StateFlow<Loadable<T>> = _state.asStateFlow()
    private var latest = 0

    init {
        refresh()
    }

    fun refresh() {
        viewModelScope.launch { load() }
    }

    suspend fun load() {
        val mine = ++latest
        _state.value = _state.value.loading()
        val answer = try {
            Loadable.Loaded(fetch())
        } catch (e: ApiException) {
            _state.value.failed(e, gone)
        }
        if (mine == latest) _state.value = answer
    }
}
