package com.productexit.app.feature.pages

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ArrowDropDown
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.productexit.app.feature.common.ErrorText
import com.productexit.app.feature.common.InlineError
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.Loading
import com.productexit.app.feature.common.PeCard
import com.productexit.app.feature.common.SectionTitle
import com.productexit.app.feature.common.SubPage
import com.productexit.app.feature.common.Tone
import com.productexit.app.ui.GuideRoute
import com.productexit.app.ui.LocalNavigator
import com.productexit.app.ui.SaleRoute
import com.productexit.app.ui.StoryRoute
import com.productexit.app.ui.ValuationRoute

/** What software businesses sold for, each category's medians, and the success stories. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SoldScreen(vm: SoldViewModel) {
    val state by vm.state.collectAsStateWithLifecycle()
    val navigator = LocalNavigator.current
    SubPage("Recently sold") { modifier ->
        PullToRefreshBox(state.refreshing, vm::refresh, modifier) {
            LazyColumn(
                Modifier.fillMaxSize(),
                contentPadding = PaddingValues(20.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                part("title") {
                    PageTitle(
                        "Recently sold",
                        Modifier.padding(bottom = 12.dp),
                        "Software businesses that closed on Product Exit. Each sale shows what the business sold for as a multiple of " +
                            "its annual revenue, and how long it took to sell. Sellers choose how much they show.",
                    )
                }
                if (state.isNothingSold) {
                    val sample = (state.aggregates as? Loadable.Loaded)?.value?.minSample ?: 0
                    part("nothing") {
                        PeCard {
                            SectionTitle("The first sales will appear here")
                            Quiet(
                                "When a deal closes on Product Exit, the seller chooses whether the sale is shown here, by name or " +
                                    "anonymously. Category medians appear once a category has $sample public sales. Until then, the " +
                                    "valuation calculator prices a software or SaaS business from its revenue, growth and churn.",
                                Modifier.padding(top = 8.dp),
                            )
                            LinkButton("Estimate a business's value", { navigator.go(ValuationRoute) })
                            LinkButton("How to value a SaaS business", { navigator.go(GuideRoute("how-to-value-a-saas")) })
                        }
                    }
                } else {
                    part("medians") { Medians(state.aggregates, vm) }
                    part("filter") {
                        FlowRow(Modifier.fillMaxWidth(), Arrangement.SpaceBetween, itemVerticalAlignment = Alignment.CenterVertically) {
                            SectionTitle("Sales")
                            CategoryFilter(state, vm::choose)
                        }
                    }
                    sales(state, vm, onOpen = { navigator.go(SaleRoute(it.id)) }, onValue = { navigator.go(ValuationRoute) })
                }
                if (state.stories.isNotEmpty()) {
                    part("stories") { SectionTitle("Success stories", Modifier.padding(top = 16.dp)) }
                    items(state.stories, { "story ${it.id}" }) { story ->
                        PeCard(Modifier.widthIn(max = 680.dp), { navigator.go(StoryRoute(story.id)) }) {
                            Text(story.headline, style = MaterialTheme.typography.titleMedium)
                            Quiet(story.excerpt, Modifier.padding(top = 6.dp))
                        }
                    }
                }
            }
        }
    }
}

private fun LazyListScope.part(key: String, content: @Composable () -> Unit) =
    item(key) { Box(Modifier.widthIn(max = 680.dp).fillMaxWidth()) { content() } }

private fun LazyListScope.sales(state: SoldState, vm: SoldViewModel, onOpen: (SoldSale) -> Unit, onValue: () -> Unit) {
    when (val sales = state.sales) {
        Loadable.Loading -> part("loading") { Loading(Modifier.fillMaxWidth().height(120.dp)) }
        is Loadable.Failed -> part("failed") { InlineError("Couldn't load the sales. ${sales.message}", vm::refresh) }
        is Loadable.Loaded -> {
            sales.refreshError?.let { part("old") { ErrorText("This may be out of date. $it") } }
            if (sales.value.isEmpty()) {
                part("empty") {
                    PeCard {
                        SectionTitle(if (state.category == null) "No public sales yet" else "No public sales in this category yet")
                        Quiet(
                            "Sellers choose whether a closed deal is shown here. The valuation calculator gives a price range in the meantime.",
                            Modifier.padding(top = 8.dp),
                        )
                        if (state.category != null) LinkButton("Show all categories", { vm.choose(null) })
                        LinkButton("Estimate a business's value", onValue)
                    }
                }
            }
            items(sales.value, { it.id }) { SaleCard(it) { onOpen(it) } }
        }
    }
}

@Composable
private fun Medians(state: Loadable<SoldAggregates>, vm: SoldViewModel) {
    Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
        SectionTitle("Category medians")
        when (state) {
            Loadable.Loading -> Loading(Modifier.fillMaxWidth())
            is Loadable.Failed -> InlineError(state.message, vm::refresh)
            is Loadable.Loaded -> {
                val rows = state.value.withSales
                if (rows.isEmpty()) {
                    Quiet("No sales are public yet. Medians appear once a category has ${state.value.minSample} public sales.")
                } else {
                    Surface(
                        shape = MaterialTheme.shapes.large, border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                    ) {
                        Column {
                            rows.forEachIndexed { index, row ->
                                if (index > 0) HorizontalDivider()
                                Column(
                                    Modifier.fillMaxWidth().clickable(onClickLabel = "Show the sales in this category") { vm.choose(row.category) }
                                        .semantics(mergeDescendants = true) {}.padding(horizontal = 16.dp, vertical = 12.dp),
                                ) {
                                    Text(row.label, fontWeight = FontWeight.Medium)
                                    Quiet(state.value.line(row))
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun CategoryFilter(state: SoldState, onChoose: (String?) -> Unit) {
    var open by remember { mutableStateOf(false) }
    val chosen = state.categoryLabel ?: "All categories"
    Box {
        TextButton({ open = true }, Modifier.heightIn(min = 48.dp).semantics { contentDescription = "Category: $chosen" }) {
            Text(chosen)
            Icon(Icons.Rounded.ArrowDropDown, null)
        }
        DropdownMenu(open, { open = false }) {
            val all = listOf<Pair<String?, String>>(null to "All categories")
            (all + (state.aggregates as? Loadable.Loaded)?.value?.choices.orEmpty()).forEach { (category, label) ->
                DropdownMenuItem({ Text(label) }, {
                    open = false
                    onChoose(category)
                })
            }
        }
    }
}

@Composable
private fun SaleCard(sale: SoldSale, onClick: () -> Unit) {
    PeCard(Modifier.widthIn(max = 680.dp), onClick) {
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Quiet("${sale.categoryLabel} · sold ${sale.completedOn.shortDate()}")
            Text(sale.title, style = MaterialTheme.typography.titleMedium)
            Text(sale.price(), style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
            Quiet(sale.facts)
            Tags(sale.badgeLabels, tone = Tone.Good)
        }
    }
}

/** One public sale. A masked one is its category and ranges only. */
@Composable
fun SaleScreen(vm: PageViewModel<SoldSale>) {
    val state by vm.state.collectAsStateWithLifecycle()
    val navigator = LocalNavigator.current
    SubPage((state as? Loadable.Loaded)?.value?.title ?: "Sale") { modifier ->
        RefreshablePage(state, vm::refresh, modifier) { sale ->
            Quiet("${sale.categoryLabel} · sold ${sale.completedOn.shortDate()}")
            PageTitle(sale.title)
            PeCard {
                Column(verticalArrangement = Arrangement.spacedBy(16.dp)) {
                    Fact(if (sale.isPriceExact) "Sale price" else "Price range", sale.price())
                    Fact("Multiple", sale.multiple ?: "No revenue at sale")
                    Fact("Revenue at sale", sale.mrrBand)
                    Fact("Business model", sale.businessModelText)
                    sale.daysToSell?.let { Fact("Time to sell", daysText(it)) }
                }
            }
            Tags(sale.badgeLabels, tone = Tone.Good)
            Quiet("Thinking of selling a business like this?", large = true)
            LinkButton("Estimate its value", { navigator.go(ValuationRoute) })
        }
    }
}

/** A success story both sides agreed to publish, with the deal's timeline. */
@Composable
fun StoryScreen(vm: PageViewModel<SuccessStory>) {
    val state by vm.state.collectAsStateWithLifecycle()
    val navigator = LocalNavigator.current
    SubPage("Success story") { modifier ->
        RefreshablePage(state, vm::refresh, modifier) { story ->
            PageTitle(story.headline)
            Quiet(story.outcome(), large = true)
            LinkButton("See the sale", { navigator.go(SaleRoute(story.sale.id)) })
            story.paragraphs.forEach { Text(it, style = MaterialTheme.typography.bodyLarge) }
            story.quotes.forEach { quote ->
                Row(Modifier.height(IntrinsicSize.Min).semantics(mergeDescendants = true) {}) {
                    Box(Modifier.width(4.dp).fillMaxHeight().background(MaterialTheme.colorScheme.primary))
                    Column(Modifier.padding(start = 14.dp), Arrangement.spacedBy(6.dp)) {
                        Text("“${quote.text}”", style = MaterialTheme.typography.titleMedium)
                        Quiet(quote.byline)
                    }
                }
            }
            if (story.timeline.isNotEmpty()) {
                SectionTitle("How the deal went")
                story.timeline.forEach { event ->
                    Row(Modifier.semantics(mergeDescendants = true) {}, Arrangement.spacedBy(12.dp)) {
                        Box(Modifier.padding(top = 7.dp).size(10.dp).background(MaterialTheme.colorScheme.primary, CircleShape))
                        Column {
                            Text(event.label, fontWeight = FontWeight.Medium)
                            Quiet(event.at.shortDate())
                        }
                    }
                }
            }
        }
    }
}
