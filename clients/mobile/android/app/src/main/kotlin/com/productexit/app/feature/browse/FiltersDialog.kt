package com.productexit.app.feature.browse

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material3.Checkbox
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.productexit.app.feature.browse.FilterDraft.Field
import com.productexit.app.feature.common.BackButton
import com.productexit.app.feature.common.ConfirmDialog
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.LoadableContent
import com.productexit.app.feature.common.Message
import com.productexit.app.feature.common.NavRow
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.SectionTitle
import com.productexit.app.feature.common.TitledScreen
import com.productexit.app.model.ListingType
import java.text.NumberFormat
import java.util.Currency

/** Every filter and the order of results. Nothing changes until "Show N results". */
@Composable
fun FiltersDialog(
    state: FilterSheetState,
    categories: Loadable<List<CategoryPage>>,
    priceCurrency: String?,
    change: ((FilterDraft) -> FilterDraft) -> Unit,
    onReloadCategories: () -> Unit,
    onApply: () -> Boolean,
    onClose: () -> Unit,
) {
    val draft = state.draft ?: return
    var choosing by rememberSaveable { mutableStateOf(false) }
    var asking by rememberSaveable { mutableStateOf(false) }
    val leave = { if (choosing) choosing = false else if (state.hasChanges) asking = true else onClose() }
    Dialog(leave, DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
        BackHandler(onBack = leave)
        Box(Modifier.imePadding()) {
            if (choosing) {
                CategoryChooser(categories, draft.filter.categories, onReloadCategories, onBack = { choosing = false }) { chosen ->
                    change { it.choosing { filter -> filter.copy(categories = chosen) } }
                }
            } else {
                Filters(state, draft, categories, priceCurrency, change, { choosing = true }, onApply, leave)
            }
        }
        if (asking) {
            ConfirmDialog(
                "Discard your changes to the filters?", "Your results stay as they are.", "Discard changes",
                onConfirm = {
                    asking = false
                    onClose()
                },
                onDismiss = { asking = false }, danger = true, dismiss = "Keep choosing",
            )
        }
    }
}

@Composable
private fun Filters(
    state: FilterSheetState,
    draft: FilterDraft,
    categories: Loadable<List<CategoryPage>>,
    priceCurrency: String?,
    change: ((FilterDraft) -> FilterDraft) -> Unit,
    onChooseCategories: () -> Unit,
    onApply: () -> Boolean,
    onClose: () -> Unit,
) {
    val filter = draft.filter
    val problems = draft.problems
    val focus = remember { Field.entries.associateWith { FocusRequester() } }
    fun choose(edit: (ListingFilter) -> ListingFilter) = change { it.choosing(edit) }

    @Composable
    fun field(field: Field, label: String, keyboard: KeyboardType, isPrice: Boolean = false) = OutlinedTextField(
        draft.text(field),
        { text -> change { it.typing(field, text.take(20)) } },
        Modifier.fillMaxWidth().focusRequester(focus.getValue(field)),
        label = { Text(label) },
        prefix = if (isPrice) draft.currency?.let { { Text(symbol(it)) } } else null,
        suffix = if (isPrice) null else { { Text("%", Modifier.semantics { contentDescription = "percent" }) } },
        isError = field in problems,
        supportingText = problems[field]?.let { { Text(it) } },
        singleLine = true,
        keyboardOptions = KeyboardOptions(
            autoCorrectEnabled = false,
            keyboardType = keyboard,
            imeAction = if (field == Field.entries.last()) ImeAction.Done else ImeAction.Next,
        ),
    )

    TitledScreen(
        "Filters",
        navigationIcon = { IconButton(onClose) { Icon(Icons.Rounded.Close, "Close filters") } },
        actions = {
            TextButton({ change(FilterDraft::reset) }, enabled = draft != draft.reset()) { Text("Reset") }
        },
        bottomBar = {
            Surface(tonalElevation = 3.dp) {
                PeButton(
                    if (problems.isEmpty()) state.showLabel else "Fix the fields above",
                    // Not disabled with a problem: it goes to the field.
                    { if (!onApply()) Field.entries.firstOrNull { it in problems }?.let { focus.getValue(it).requestFocus() } },
                    Modifier.navigationBarsPadding().padding(horizontal = 20.dp, vertical = 12.dp),
                )
            }
        },
    ) { modifier ->
        FormColumn(modifier) {
            Choices("Sort by", ListingSort.entries, { it.label }, { it == filter.sort }) { choose { f -> f.copy(sort = it) } }
            Choices("Stage", stageChoices, { it.second }, { it.first == filter.stage }) { choose { f -> f.copy(stage = it.first) } }
            Column {
                SectionTitle("Category")
                NavRow("Categories", onChooseCategories, detail = chosenCategories(filter.categories, categories.valueOrNull.orEmpty()))
            }
            // Not there when the server can't filter by it.
            Choices("Type", state.typeOptions, ::assetTypeName, { it in filter.assetTypes }) {
                choose { f -> f.copy(assetTypes = f.assetTypes.toggled(it)) }
            }
            Choices("Billing model", BillingModel.entries, { it.label }, { it in filter.billingModels }) {
                choose { f -> f.copy(billingModels = f.billingModels.toggled(it)) }
            }
            Choices("Format", listOf(null, ListingType.FixedPrice, ListingType.Auction), { it?.label ?: "Any format" }, { it == filter.format }) {
                choose { f -> f.copy(format = it) }
            }
            SectionTitle("Price")
            field(Field.MinPrice, "Minimum price", KeyboardType.Number, isPrice = true)
            field(Field.MaxPrice, "Maximum price", KeyboardType.Number, isPrice = true)
            Note(priceNote(draft.currency, priceCurrency))
            SectionTitle("Verification")
            Toggle("Verified revenue only", filter.revenueVerified) { choose { f -> f.copy(revenueVerified = it) } }
            Toggle("Code scan passed", filter.codeScanPassed) { choose { f -> f.copy(codeScanPassed = it) } }
            SectionTitle("SaaS metrics")
            field(Field.MaxChurn, "Churn at most (monthly)", KeyboardType.Decimal)
            field(Field.MinNrr, "Net revenue retention at least", KeyboardType.Decimal)
            // These two can be negative, which a number keyboard may not be able to type.
            field(Field.MinGrowth, "MRR growth at least (monthly)", KeyboardType.Text)
            field(Field.MinMargin, "Profit margin at least", KeyboardType.Text)
            Note("Listings that keep their financials behind an NDA are left out when you use these.")
            Choices("Tech stack", state.techOptions, { it }, { it in filter.techStack }) {
                choose { f -> f.copy(techStack = f.techStack.toggled(it)) }
            }
        }
    }
}

private fun <T> List<T>.toggled(value: T): List<T> = if (value in this) this - value else this + value

@Composable
private fun <T> Choices(title: String, options: List<T>, label: (T) -> String, isChosen: (T) -> Boolean, onClick: (T) -> Unit) {
    if (options.isEmpty()) return
    Column {
        SectionTitle(title)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            options.forEach { FilterChip(isChosen(it), { onClick(it) }, { Text(label(it)) }) }
        }
    }
}

@Composable
private fun Toggle(label: String, on: Boolean, onChange: (Boolean) -> Unit) {
    Row(
        Modifier.fillMaxWidth().heightIn(min = 48.dp).toggleable(on, role = Role.Switch, onValueChange = onChange),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(label, Modifier.weight(1f).padding(end = 12.dp))
        Switch(on, onCheckedChange = null)
    }
}

@Composable
private fun Note(text: String) = Text(text, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)

private fun symbol(currency: String): String = runCatching { Currency.getInstance(currency).symbol }.getOrDefault(currency)

internal fun priceNote(currency: String?, shown: String?): String = when (currency) {
    null -> "In each listing's own currency. Choose a display currency in Account to compare prices in one."
    shown -> "In $currency, your display currency, converted at today's rate for listings priced in another. Change your display currency in Account."
    else -> "In $currency, the currency these bounds were typed in. Clear them to use your display currency, which you change in Account."
}

internal fun chosenCategories(chosen: List<String>, all: List<CategoryPage>): String = when (chosen.size) {
    0 -> "All"
    1 -> all.firstOrNull { it.category == chosen[0] }?.label ?: nameFromSlug(chosen[0])
    else -> "${chosen.size} chosen"
}

/** Chooses categories by searching their names, with how many listings each has. */
@Composable
private fun CategoryChooser(
    categories: Loadable<List<CategoryPage>>,
    chosen: List<String>,
    onRetry: () -> Unit,
    onBack: () -> Unit,
    onChange: (List<String>) -> Unit,
) {
    var text by rememberSaveable { mutableStateOf("") }
    TitledScreen(
        "Categories",
        navigationIcon = { BackButton(onBack) },
        actions = { if (chosen.isNotEmpty()) TextButton({ onChange(emptyList()) }) { Text("Clear") } },
    ) { modifier ->
        LoadableContent(categories, onRetry, modifier, "Couldn't load the categories") { all ->
            val shown = CategoryPage.matching(text, all, chosen)
            Column(modifier) {
                OutlinedTextField(
                    text, { text = it }, Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp),
                    label = { Text("Find a category") }, singleLine = true,
                    keyboardOptions = KeyboardOptions(autoCorrectEnabled = false, imeAction = ImeAction.Search),
                )
                if (shown.isEmpty()) Message("No matches", "No categories match. Try another word.", Modifier.fillMaxWidth())
                LazyColumn {
                    items(shown, key = { it.category }) { category ->
                        val on = category.category in chosen
                        Row(
                            Modifier.fillMaxWidth().heightIn(min = 48.dp)
                                .toggleable(on, role = Role.Checkbox) { onChange(chosen.toggled(category.category)) }
                                .padding(horizontal = 16.dp, vertical = 8.dp),
                            horizontalArrangement = Arrangement.spacedBy(12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Checkbox(on, onCheckedChange = null)
                            Text(category.label, Modifier.weight(1f))
                            Text(
                                NumberFormat.getIntegerInstance().format(category.listings),
                                Modifier.semantics { contentDescription = listingCount(category.listings) },
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
            }
        }
    }
}
