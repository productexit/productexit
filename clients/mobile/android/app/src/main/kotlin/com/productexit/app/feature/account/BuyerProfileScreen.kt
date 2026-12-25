package com.productexit.app.feature.account

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.AccountBalance
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.Drafts
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.lifecycle.createSavedStateHandle
import androidx.lifecycle.viewmodel.compose.viewModel
import com.productexit.app.feature.auth.FieldAnchor
import com.productexit.app.feature.auth.FormField
import com.productexit.app.feature.auth.GoToProblem
import com.productexit.app.feature.auth.Intro
import com.productexit.app.feature.auth.Muted
import com.productexit.app.feature.auth.Notice
import com.productexit.app.feature.auth.Problem
import com.productexit.app.feature.auth.Success
import com.productexit.app.feature.auth.anchor
import com.productexit.app.feature.auth.rememberAnchors
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.LoadableContent
import com.productexit.app.feature.common.NavRow
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.SectionTitle
import com.productexit.app.ui.LocalNavigator
import com.productexit.app.ui.ProofOfFundsRoute
import com.productexit.app.ui.SavedPart
import com.productexit.app.ui.SavedRoute

/** What a buyer buys, which sellers see when they offer, bid or sign an NDA, and their proof of funds. */
@Composable
internal fun BuyerProfileScreen() = Personal("Buyer profile", "Sign in to edit your buyer profile.") { user, account ->
    val viewModel = viewModel(key = "buyer-${user.id}") { BuyerProfileViewModel(account, createSavedStateHandle()) }
    val state = viewModel.state
    val anchors = rememberAnchors(BuyerField.entries)
    // Also on coming back, as from Proof of funds.
    LaunchedEffect(viewModel) { viewModel.load() }
    GoToProblem(state.attempt, state.firstProblem, anchors)

    GuardedPage("Buyer profile", hasChanges = state.hasChanges) { modifier ->
        LoadableContent(state.loading, viewModel::load, modifier) {
            FormColumn(modifier) { Fields(viewModel, state, anchors) }
        }
    }
}

@Composable
private fun Fields(viewModel: BuyerProfileViewModel, state: BuyerProfileUiState, anchors: Map<BuyerField, FieldAnchor>) {
    val navigator = LocalNavigator.current
    val form = state.form

    @Composable
    fun text(
        label: String, field: BuyerField, value: String, keyboard: KeyboardOptions, hint: String? = null, prefix: String? = null,
        change: BuyerForm.(String) -> BuyerForm,
    ) = FormField(
        label, value, { typed -> viewModel.edit(field) { change(typed) } }, hint = hint, problem = state.problems[field],
        anchor = anchors[field], prefix = prefix, keyboard = keyboard,
    )

    Intro("Buyer profile", "Sellers see this when you offer, bid or sign an NDA. Your email stays private.")
    Column(
        Modifier.clearAndSetSemantics { contentDescription = "Your profile is ${state.completeness} percent complete" },
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Text("${state.completeness}% complete", style = MaterialTheme.typography.titleSmall)
        LinearProgressIndicator({ state.completeness / 100f }, Modifier.fillMaxWidth())
    }
    RowGroup {
        NavRow("Proof of funds", { navigator.go(ProofOfFundsRoute) }, detail = state.proof.label, icon = Icons.Rounded.AccountBalance)
    }
    BuyerTypeChoice(viewModel, state, anchors[BuyerField.BuyerType])

    val words = KeyboardOptions(KeyboardCapitalization.Sentences, imeAction = ImeAction.Next)
    val amount = KeyboardOptions(keyboardType = KeyboardType.Decimal, imeAction = ImeAction.Next)
    val link = KeyboardOptions(
        KeyboardCapitalization.None, autoCorrectEnabled = false, keyboardType = KeyboardType.Uri, imeAction = ImeAction.Next,
    )
    text("Company, fund or search fund", BuyerField.CompanyName, form.companyName, words) { copy(companyName = it) }
    FormField(
        "About you as a buyer", form.about, { typed -> viewModel.edit(BuyerField.About) { copy(about = typed) } },
        hint = "What you buy, how you run what you buy, and how fast you close. Up to 2,000 characters.",
        problem = state.problems[BuyerField.About], anchor = anchors[BuyerField.About], singleLine = false, minLines = 4,
        keyboard = KeyboardOptions(KeyboardCapitalization.Sentences),
    )
    text("Minimum budget (USD)", BuyerField.BudgetMin, form.budgetMin, amount, prefix = "$") { copy(budgetMin = it) }
    text("Maximum budget (USD)", BuyerField.BudgetMax, form.budgetMax, amount, prefix = "$") { copy(budgetMax = it) }
    text("Minimum MRR (USD)", BuyerField.MinMrr, form.minMrr, amount, "The least you'll consider.", "$") { copy(minMrr = it) }
    text("Maximum MRR (USD)", BuyerField.MaxMrr, form.maxMrr, amount, "The most you'll consider.", "$") { copy(maxMrr = it) }
    state.budgetSellersSee?.let { Muted(it) }
    Choices(
        "Categories", BuyerChoices.categories, form.categories, BuyerChoices::category, viewModel::toggleCategory,
        state.problems[BuyerField.Categories], anchors[BuyerField.Categories],
    )
    Choices(
        "Business models", BuyerChoices.businessModels, form.businessModels, BuyerChoices::model, viewModel::toggleModel,
        state.problems[BuyerField.BusinessModels], anchors[BuyerField.BusinessModels],
    )
    text(
        "Acquisitions you've completed", BuyerField.Acquisitions, form.acquisitions,
        KeyboardOptions(keyboardType = KeyboardType.Number, imeAction = ImeAction.Next),
    ) { copy(acquisitions = it) }
    text("LinkedIn", BuyerField.Linkedin, form.linkedin, link, "https://www.linkedin.com/in/…") { copy(linkedin = it) }
    text("Website", BuyerField.Website, form.website, link) { copy(website = it) }
    SwitchRow(
        "Let sellers invite me to their listings",
        "When a listing fits what you buy, its seller can send you an invitation, at most five a week. They don't see who you are.",
        form.openToInvitations, { on -> viewModel.edit(BuyerField.OpenToInvitations) { copy(openToInvitations = on) } },
    )
    RowGroup { NavRow("Your invitations", { navigator.tab(SavedRoute(SavedPart.Invitations)) }, icon = Icons.Rounded.Drafts) }
    Notice(state.notice)
    Success("Saved. Your profile is ${state.completeness}% complete.".takeIf { state.saved })
    PeButton("Save buyer profile", viewModel::save, busy = state.busy)
}

@Composable
private fun BuyerTypeChoice(viewModel: BuyerProfileViewModel, state: BuyerProfileUiState, anchor: FieldAnchor?) {
    val chosen = state.form.buyerType
    Column(Modifier.fillMaxWidth().anchor(anchor)) {
        SectionTitle("Buyer type")
        // A type this version doesn't know stays until they choose another.
        if (chosen.isNotEmpty() && BuyerType.entries.none { it.wire == chosen }) BuyerType.label(chosen)?.let { Muted(it) }
        Column(Modifier.selectableGroup()) {
            BuyerType.entries.forEach { type ->
                val isChosen = type.wire == chosen
                Row(
                    Modifier.fillMaxWidth().heightIn(min = 48.dp).selectable(isChosen, role = Role.RadioButton) {
                        viewModel.edit(BuyerField.BuyerType) { copy(buyerType = type.wire) }
                    },
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    RadioButton(isChosen, onClick = null)
                    Text(type.label)
                }
            }
        }
        Problem(state.problems[BuyerField.BuyerType])
    }
}

/** Chips to turn on and off. Ones the website added and this version doesn't list stay, and can be removed. */
@Composable
private fun Choices(
    title: String, all: List<String>, chosen: List<String>, label: (String) -> String, toggle: (String) -> Unit, problem: String?,
    anchor: FieldAnchor?,
) {
    Column(Modifier.anchor(anchor)) {
        SectionTitle(title)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            (all + chosen.filter { it !in all }).forEach { value ->
                val isOn = value in chosen
                FilterChip(
                    isOn, { toggle(value) }, { Text(label(value)) }, Modifier.heightIn(min = 48.dp),
                    leadingIcon = if (isOn) { { Icon(Icons.Rounded.Check, contentDescription = null) } } else null,
                )
            }
        }
        Problem(problem)
    }
}

/** Something to turn on and off, with its words as part of the target. */
@Composable
internal fun SwitchRow(title: String, detail: String, on: Boolean, onChange: (Boolean) -> Unit, modifier: Modifier = Modifier) = Row(
    modifier.fillMaxWidth().toggleable(on, role = Role.Switch, onValueChange = onChange),
    horizontalArrangement = Arrangement.spacedBy(16.dp),
    verticalAlignment = Alignment.CenterVertically,
) {
    Column(Modifier.weight(1f)) {
        Text(title, style = MaterialTheme.typography.bodyLarge)
        Muted(detail)
    }
    Switch(on, onCheckedChange = null)
}
