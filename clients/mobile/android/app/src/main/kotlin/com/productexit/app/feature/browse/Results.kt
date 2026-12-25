package com.productexit.app.feature.browse

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyGridScope
import androidx.compose.foundation.lazy.grid.LazyGridState
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import com.productexit.app.feature.common.Action
import com.productexit.app.feature.common.InlineError
import com.productexit.app.feature.common.ListingCard
import com.productexit.app.feature.common.Loading
import com.productexit.app.feature.common.Message
import com.productexit.app.feature.common.SectionTitle
import com.productexit.app.feature.saved.CardActions
import com.productexit.app.model.ListingSummary

/** One column on a phone, more on a tablet. Large text gets fewer. */
@Composable
fun ListingGrid(state: LazyGridState, modifier: Modifier = Modifier, content: LazyGridScope.() -> Unit) {
    val scale = LocalDensity.current.fontScale.coerceAtLeast(1f)
    LazyVerticalGrid(
        GridCells.Adaptive(320.dp * scale),
        modifier.fillMaxSize(),
        state,
        contentPadding = PaddingValues(16.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
        horizontalArrangement = Arrangement.spacedBy(16.dp),
        content = content,
    )
}

/** An item across every column. */
fun LazyGridScope.wide(key: String, content: @Composable () -> Unit) = item(key, span = { GridItemSpan(maxLineSpan) }) { content() }

/** The results, under whatever [header] puts above them. Pulling works in every state, because it is always a list. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SearchResults(
    search: SearchState,
    grid: LazyGridState,
    cards: CardActions,
    empty: @Composable () -> Unit,
    onRefresh: () -> Unit,
    onRetry: () -> Unit,
    onMore: () -> Unit,
    modifier: Modifier = Modifier,
    header: LazyGridScope.() -> Unit,
) {
    val nearEnd by remember(grid) {
        derivedStateOf {
            val layout = grid.layoutInfo
            val last = layout.visibleItemsInfo.lastOrNull()?.index ?: 0
            layout.totalItemsCount > 0 && last >= layout.totalItemsCount - LOAD_AHEAD
        }
    }
    // After a failure only "Try again" loads more, or scrolling would hammer the server.
    LaunchedEffect(nearEnd, search.nextOffset, search.loading, search.moreError) {
        if (nearEnd && search.moreError == null) onMore()
    }
    PullToRefreshBox(search.refreshing, onRefresh, modifier.fillMaxSize()) {
        ListingGrid(grid) {
            header()
            val listings = search.listings
            search.summary?.let { summary ->
                wide("summary") {
                    Text(
                        summary,
                        Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            when {
                listings == null && search.error != null -> wide("error") {
                    Message("Couldn't load listings", search.error, Modifier.fillMaxWidth(), Action("Try again", onRetry))
                }
                listings == null -> wide("loading") { Loading(Modifier.fillMaxWidth().padding(48.dp)) }
                else -> {
                    if (search.error != null) wide("refresh-error") { InlineError("Couldn't refresh. ${search.error}", onRetry) }
                    if (listings.isEmpty() && !search.loading) wide("empty", empty)
                    items(listings, key = { it.id }, contentType = { "listing" }) { listing ->
                        ListingCard(
                            listing,
                            onClick = { cards.open(listing) },
                            // Results for the last search, while the next is on its way.
                            Modifier.alpha(if (search.loading && !search.refreshing) 0.6f else 1f),
                            now = cards.now,
                            watching = listing.id in cards.watched,
                            onWatch = { cards.watch(listing, it) },
                        )
                    }
                }
            }
            if (search.loadingMore) {
                wide("more") {
                    Box(Modifier.fillMaxWidth().padding(16.dp), contentAlignment = Alignment.Center) {
                        CircularProgressIndicator(Modifier.semantics { contentDescription = "Loading more listings" })
                    }
                }
            } else if (search.moreError != null) {
                wide("more-error") { InlineError(search.moreError, onMore) }
            }
        }
    }
}

/** Paid placements, kept apart from the results, whose order they never change. */
@Composable
fun FeaturedStrip(listings: List<ListingSummary>, cards: CardActions) {
    Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Column {
            SectionTitle("Featured")
            Text(
                "Sellers pay to appear here. It doesn't change the order of the results.",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        val card: @Composable (ListingSummary, Modifier) -> Unit = { listing, modifier ->
            ListingCard(
                listing, { cards.open(listing) }, modifier, cards.now,
                watching = listing.id in cards.watched, onWatch = { cards.watch(listing, it) },
            )
        }
        if (LocalDensity.current.fontScale >= 1.5f) {
            // Too tall to page through sideways.
            listings.forEach { card(it, Modifier) }
        } else {
            // The server rotates them. A new order starts from its first card, not from wherever the old first one went.
            key(listings.map { it.id }) {
                LazyRow(horizontalArrangement = Arrangement.spacedBy(16.dp)) {
                    items(listings, key = { it.id }) { card(it, Modifier.widthIn(max = 420.dp).fillParentMaxWidth(if (listings.size == 1) 1f else 0.88f)) }
                }
            }
        }
    }
}

private const val LOAD_AHEAD = 4
