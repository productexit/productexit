package com.productexit.app.feature.browse

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.BookmarkBorder
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.FilterList
import androidx.compose.material.icons.rounded.MoreVert
import androidx.compose.material3.AssistChip
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.InputChip
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.productexit.app.R
import com.productexit.app.feature.common.Action
import com.productexit.app.feature.common.InlineError
import com.productexit.app.feature.common.LocalCore
import com.productexit.app.feature.common.Message
import com.productexit.app.feature.common.SectionTitle
import com.productexit.app.feature.common.SubPage
import com.productexit.app.feature.common.TabScreen
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.saved.SavedModule
import com.productexit.app.feature.saved.rememberCardActions
import com.productexit.app.feature.saved.saveSearch
import com.productexit.app.model.Stage
import com.productexit.app.ui.CategoryRoute
import com.productexit.app.ui.GuidesRoute
import com.productexit.app.ui.LocalNavigator
import com.productexit.app.ui.NewsletterRoute
import com.productexit.app.ui.SoldRoute
import com.productexit.app.ui.ValuationRoute
import java.text.NumberFormat
import kotlinx.coroutines.launch

/** The marketplace. Works signed out; whoever signs in gets their own results. */
@Composable
fun BrowseScreen(viewModel: BrowseViewModel, saved: SavedModule) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val filter by viewModel.filter.collectAsStateWithLifecycle()
    val sheet by viewModel.filters.state.collectAsStateWithLifecycle()
    val grid = rememberLazyGridState()
    val scope = rememberCoroutineScope()
    val navigator = LocalNavigator.current
    val core = LocalCore.current
    val cards = rememberCardActions(saved.watchlist)
    fun toTop() = scope.launch { grid.scrollToItem(0) }

    LaunchedEffect(Unit) { saved.takeSearch()?.let(viewModel::open) }

    TabScreen("Browse", actions = { PublicMenu() }) { modifier ->
        Column(modifier) {
            SearchField(filter.text) {
                viewModel.setQuery(it)
                toTop()
            }
            SearchResults(
                state.search,
                grid,
                cards,
                empty = {
                    if (filter.isFiltered) {
                        Message(
                            "No listings match these filters", "Widen the filters, or clear them to see every listing.", Modifier.fillMaxWidth(),
                            Action("Clear all filters") { viewModel.set(ListingFilter(sort = filter.sort)) },
                        )
                    } else {
                        Message(
                            "No listings yet",
                            "Nothing is for sale right now. Get listing alerts, above, and we'll email you when one is listed. Pull down to check again.",
                            Modifier.fillMaxWidth(),
                        )
                    }
                },
                onRefresh = {
                    viewModel.refresh()
                    saved.watchlist.load()
                },
                onRetry = viewModel::retry,
                onMore = viewModel::loadMore,
            ) {
                wide("filters") {
                    FilterBar(
                        filter,
                        label = { filter.label(it, state::categoryName, state.search.currency) },
                        onOpen = viewModel::openFilters,
                        onRemove = { viewModel.set(filter.removing(it)) },
                    )
                }
                state.copy(filter = filter).saveOffer?.let { offer ->
                    wide("save") { SaveSearchButton(offer) { navigator.saveSearch(core, filter, filter.searchName(state::categoryName)) } }
                }
                if (!filter.isFiltered) {
                    if (state.featured.isNotEmpty()) wide("featured") { FeaturedStrip(state.featured, cards) }
                    // Nothing while they load or if they can't: the filters offer categories too.
                    val categories = state.categories.valueOrNull.orEmpty().filter { it.listings > 0 }
                    if (categories.isNotEmpty()) wide("categories") { CategoryRow(categories) { navigator.go(CategoryRoute(it.category)) } }
                }
                wide("heading") {
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        SectionTitle(if (filter.isFiltered) "Results" else "Software for sale")
                        StageChoice(filter.stage) { viewModel.set(filter.copy(stage = it)) }
                    }
                }
            }
        }
    }
    if (sheet.draft != null) {
        FiltersDialog(
            sheet,
            state.categories,
            priceCurrency = state.search.currency,
            change = viewModel.filters::change,
            onReloadCategories = viewModel::loadCategories,
            onApply = { viewModel.applyFilters().also { if (it) toTop() } },
            onClose = viewModel.filters::close,
        )
    }
}

@Composable
private fun SearchField(query: String, onChange: (String) -> Unit) {
    val keyboard = LocalSoftwareKeyboardController.current
    OutlinedTextField(
        value = query,
        onValueChange = { onChange(it.take(ListingSearch.MAX_TEXT)) },
        label = { Text("Search listings") },
        placeholder = { Text("Niche, stack or keyword") },
        leadingIcon = { Icon(painterResource(R.drawable.ic_search), contentDescription = null) },
        trailingIcon = {
            if (query.isNotEmpty()) {
                IconButton({ onChange("") }) { Icon(painterResource(R.drawable.ic_close), "Clear search") }
            }
        },
        singleLine = true,
        shape = CircleShape,
        keyboardOptions = KeyboardOptions(autoCorrectEnabled = false, imeAction = ImeAction.Search),
        // Results follow the typing, so Search only has to get the keyboard out of the way.
        keyboardActions = KeyboardActions(onSearch = { keyboard?.hide() }),
        modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp),
    )
}

/** The Filters button, then each choice in force as a chip that takes it off. */
@Composable
private fun FilterBar(filter: ListingFilter, label: (ListingFilter.Chip) -> String, onOpen: () -> Unit, onRemove: (ListingFilter.Chip) -> Unit) {
    val chips = filter.chips
    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        val spoken = if (chips.isEmpty()) "Filters and sorting" else "Filters and sorting, ${chips.size} chosen"
        AssistChip(
            onOpen,
            label = { Text(if (chips.isEmpty()) "Filters" else "Filters · ${chips.size}", Modifier.semantics { contentDescription = spoken }) },
            leadingIcon = { Icon(Icons.Rounded.FilterList, contentDescription = null) },
        )
        chips.forEach { chip ->
            InputChip(
                selected = true,
                onClick = { onRemove(chip) },
                label = { Text(label(chip)) },
                trailingIcon = { Icon(Icons.Rounded.Close, contentDescription = null) },
                modifier = Modifier.semantics { onClick("Remove this filter", null) },
            )
        }
    }
}

@Composable
private fun StageChoice(stage: Stage?, onChoose: (Stage?) -> Unit) {
    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        stageChoices.forEach { (choice, label) -> FilterChip(choice == stage, { onChoose(choice) }, { Text(label) }) }
    }
}

internal val stageChoices = listOf(null to "All stages", Stage.PostRevenue to "Post-revenue", Stage.PreRevenue to "Pre-revenue")

internal fun listingCount(count: Int): String =
    "${NumberFormat.getIntegerInstance().format(count)} ${if (count == 1) "listing" else "listings"}"

@Composable
private fun CategoryRow(categories: List<CategoryPage>, onOpen: (CategoryPage) -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        SectionTitle("Categories")
        LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            items(categories, key = { it.category }) { category ->
                AssistChip(
                    { onOpen(category) },
                    label = {
                        Text(
                            "${category.label} ${NumberFormat.getIntegerInstance().format(category.listings)}",
                            Modifier.semantics { contentDescription = "${category.label}, ${listingCount(category.listings)}" },
                        )
                    },
                )
            }
        }
    }
}

/** Saves a search. Signed out, they sign in first. */
@Composable
private fun SaveSearchButton(label: String, onClick: () -> Unit) {
    TextButton(onClick, Modifier.heightIn(min = 48.dp)) {
        Icon(Icons.Rounded.BookmarkBorder, contentDescription = null)
        Text(label, Modifier.padding(start = 8.dp))
    }
}

/** Public pages that aren't in a tab. */
@Composable
private fun PublicMenu() {
    val navigator = LocalNavigator.current
    var open by remember { mutableStateOf(false) }
    IconButton({ open = true }) { Icon(Icons.Rounded.MoreVert, "More from Product Exit") }
    DropdownMenu(open, { open = false }) {
        listOf(
            "Recently sold" to SoldRoute,
            "Guides" to GuidesRoute,
            "What is my SaaS worth?" to ValuationRoute,
            "The weekly digest" to NewsletterRoute,
        ).forEach { (label, route) ->
            DropdownMenuItem({ Text(label) }, {
                open = false
                navigator.go(route)
            })
        }
    }
}

/** A category's own page, as the website's `/c/<category>`. */
@Composable
fun CategoryScreen(viewModel: CategoryViewModel, saved: SavedModule) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val navigator = LocalNavigator.current
    val core = LocalCore.current
    val cards = rememberCardActions(saved.watchlist)
    val grid = rememberLazyGridState()
    val slug = viewModel.slug
    val page = state.page.valueOrNull ?: CategoryPage(slug, nameFromSlug(slug))
    val failure = state.page as? Loadable.Failed

    SubPage(page.label) { modifier ->
        if (failure?.gone == true) {
            Message("Not found", "There is no such category.", modifier)
            return@SubPage
        }
        val name = CategoryViewModel.nameInText(slug, page.label)
        SearchResults(
            state.search,
            grid,
            cards,
            empty = {
                Message(
                    "Nothing in $name yet",
                    "Nothing in $name is for sale right now. Tap “Alert me”, above, and we'll email you when one is listed.",
                    Modifier.fillMaxWidth(),
                )
            },
            onRefresh = {
                viewModel.refresh()
                saved.watchlist.load()
            },
            onRetry = viewModel::retry,
            onMore = viewModel::loadMore,
            modifier = modifier,
        ) {
            wide("intro") {
                Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    SectionTitle(page.heading)
                    page.paragraphs.forEach { Text(it) }
                    if (failure != null) InlineError(failure.message, viewModel::loadPage)
                    SaveSearchButton(CategoryViewModel.saveOffer(slug, page.label, state.search.listings?.isEmpty() == true)) {
                        navigator.saveSearch(core, viewModel.filter, page.label)
                    }
                }
            }
            if (state.featured.isNotEmpty()) wide("featured") { FeaturedStrip(state.featured, cards) }
        }
    }
}
