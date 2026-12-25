package com.productexit.app.feature.browse

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.productexit.app.R
import com.productexit.app.feature.common.Action
import com.productexit.app.feature.common.ListingCard
import com.productexit.app.feature.common.Loading
import com.productexit.app.feature.common.Message
import com.productexit.app.feature.common.TitledScreen
import com.productexit.app.model.ListingSummary
import java.time.Instant
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

@Composable
fun BrowseScreen(viewModel: BrowseViewModel, onOpen: (ListingSummary) -> Unit) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val listState = rememberLazyListState()
    val scope = rememberCoroutineScope()
    TitledScreen("Browse") { modifier ->
        Column(modifier) {
            SearchField(state.query, onChange = {
                viewModel.setQuery(it)
                scope.launch { listState.scrollToItem(0) }
            })
            Results(state, listState, viewModel, onOpen)
        }
    }
}

@Composable
private fun SearchField(query: String, onChange: (String) -> Unit) {
    val keyboard = LocalSoftwareKeyboardController.current
    OutlinedTextField(
        value = query,
        onValueChange = { onChange(it.take(MAX_QUERY)) },
        label = { Text("Search listings") },
        leadingIcon = { Icon(painterResource(R.drawable.ic_search), contentDescription = null) },
        trailingIcon = {
            if (query.isNotEmpty()) {
                IconButton({ onChange("") }) { Icon(painterResource(R.drawable.ic_close), "Clear search") }
            }
        },
        singleLine = true,
        shape = CircleShape,
        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
        // Results follow the typing, so Search only has to get the keyboard out of the way.
        keyboardActions = KeyboardActions(onSearch = { keyboard?.hide() }),
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 8.dp),
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun Results(
    state: BrowseUiState,
    listState: LazyListState,
    viewModel: BrowseViewModel,
    onOpen: (ListingSummary) -> Unit,
) {
    val nearEnd by remember {
        derivedStateOf {
            val layout = listState.layoutInfo
            val last = layout.visibleItemsInfo.lastOrNull()?.index ?: 0
            layout.totalItemsCount > 0 && last >= layout.totalItemsCount - LOAD_AHEAD
        }
    }
    // After a failure only "Try again" loads more, or scrolling would hammer the server.
    LaunchedEffect(nearEnd, state.nextOffset, state.loading, state.moreError) {
        if (nearEnd && state.moreError == null) viewModel.loadMore()
    }
    val now by produceState(Instant.now()) {
        while (true) {
            delay(30.seconds)
            value = Instant.now()
        }
    }

    PullToRefreshBox(state.refreshing, viewModel::refresh, Modifier.fillMaxSize()) {
        val listings = state.listings
        if (state.loading && !state.refreshing) {
            if (listings.isNullOrEmpty()) {
                Loading(Modifier.fillMaxSize())
            } else {
                LinearProgressIndicator(Modifier.fillMaxWidth().semantics { contentDescription = "Loading" })
            }
        }
        // Always a list, even when it holds only a message, so that pulling works.
        LazyColumn(
            Modifier.fillMaxSize(),
            state = listState,
            contentPadding = PaddingValues(16.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            if (state.error != null) {
                item(key = "error") {
                    val retry = Action("Try again", viewModel::retry)
                    if (listings.isNullOrEmpty()) {
                        Message("Listings didn't load", state.error, Modifier.fillParentMaxSize(), retry)
                    } else {
                        InlineError(state.error, viewModel::retry)
                    }
                }
            } else if (listings != null && listings.isEmpty() && !state.loading) {
                item(key = "empty") {
                    val searching = state.query.isNotBlank()
                    Message(
                        title = if (searching) "No matches" else "No listings yet",
                        text = if (searching) "Try a different search." else "Pull down to check again.",
                        modifier = Modifier.fillParentMaxSize(),
                        primary = if (searching) Action("Clear search") { viewModel.setQuery("") } else null,
                    )
                }
            }
            items(listings.orEmpty(), key = { it.id }) { ListingCard(it, onClick = { onOpen(it) }, now = now) }
            if (state.loadingMore) {
                item(key = "more") {
                    Box(Modifier.fillMaxWidth().padding(16.dp), contentAlignment = Alignment.Center) {
                        CircularProgressIndicator(Modifier.semantics { contentDescription = "Loading more" })
                    }
                }
            } else if (state.moreError != null) {
                item(key = "more-error") { InlineError(state.moreError, viewModel::loadMore) }
            }
        }
    }
}

@Composable
private fun InlineError(text: String, onRetry: () -> Unit) {
    Column(Modifier.fillMaxWidth().semantics { liveRegion = LiveRegionMode.Polite }, horizontalAlignment = Alignment.CenterHorizontally) {
        Text(text, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium)
        TextButton(onRetry, Modifier.heightIn(min = 48.dp)) { Text("Try again") }
    }
}

private const val MAX_QUERY = 100
private const val LOAD_AHEAD = 4
