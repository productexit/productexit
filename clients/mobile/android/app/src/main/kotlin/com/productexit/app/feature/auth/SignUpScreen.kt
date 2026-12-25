package com.productexit.app.feature.auth

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.error
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.unit.dp
import com.productexit.app.feature.account.LegalSummary
import com.productexit.app.feature.common.BotCheckView
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.Loading
import com.productexit.app.feature.common.Message
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.PeCard
import com.productexit.app.feature.common.SubPage
import java.util.Locale

@Composable
internal fun SignUpPage(
    viewModel: SignUpViewModel,
    siteUrl: String,
    onChooseCountry: () -> Unit,
    onRead: (LegalSummary) -> Unit,
    onSignIn: () -> Unit,
    modifier: Modifier,
) {
    val state = viewModel.state
    val anchors = rememberAnchors(SignUpField.entries)
    LaunchedEffect(viewModel) { viewModel.load() }
    GoToProblem(state.attempt, state.firstProblem, anchors)

    FormColumn(modifier) {
        Intro("Create your account", "One account for buying and selling.")
        if (state.isClosed) {
            Closed(state, viewModel::reload)
        } else {
            Fields(viewModel, state, anchors, siteUrl, onChooseCountry, onRead, onSignIn)
        }
        LinkButton("Already have an account? Sign in", onSignIn, enabled = !state.busy)
    }
}

@Composable
private fun Closed(state: SignUpUiState, onRetry: () -> Unit) {
    PeCard {
        Text(SignUpViewModel.CLOSED_TITLE, style = MaterialTheme.typography.titleMedium)
        Muted(
            "An account needs our Terms of Service and Privacy Policy, and they aren't both in force at the moment. " +
                "Try again later. You can browse listings without an account.",
            Modifier.padding(top = 8.dp),
        )
    }
    Notice(state.reloadNotice)
    PeButton("Try again", onRetry, busy = state.reloading)
}

@Composable
private fun Fields(
    viewModel: SignUpViewModel,
    state: SignUpUiState,
    anchors: Map<SignUpField, FieldAnchor>,
    siteUrl: String,
    onChooseCountry: () -> Unit,
    onRead: (LegalSummary) -> Unit,
    onSignIn: () -> Unit,
) {
    val problems = state.problems
    FormField(
        "Display name", state.displayName, viewModel::setDisplayName, hint = "Buyers and sellers see this name.",
        problem = problems[SignUpField.DisplayName], anchor = anchors[SignUpField.DisplayName],
        keyboard = KeyboardOptions(KeyboardCapitalization.Words, autoCorrectEnabled = false, imeAction = ImeAction.Next),
    )
    EmailField(state.email, viewModel::setEmail, problem = problems[SignUpField.Email], anchor = anchors[SignUpField.Email])
    if (state.suggestsSignIn && SignUpField.Email in problems) LinkButton("Sign in with this email", onSignIn)
    PasswordField(
        "Password", state.password, viewModel::setPassword, hint = "At least 12 characters.",
        problem = problems[SignUpField.Password], anchor = anchors[SignUpField.Password], isNew = true,
    )
    ChoiceField(
        "Country of residence", state.country?.name, "Select a country", onChooseCountry,
        problem = problems[SignUpField.Country], anchor = anchors[SignUpField.Country],
    )
    CheckRow(
        "I confirm that I am at least 18 years old and eligible to use Product Exit.",
        state.eligible, viewModel::setEligible, problems[SignUpField.Eligibility], anchors[SignUpField.Eligibility],
    )
    Agreement(viewModel, state, anchors[SignUpField.Agreement], onRead)
    BotCheckView(viewModel.botCheck, siteUrl, onRetryLoad = viewModel::loadBotCheck)
    Notice(state.notice)
    if (state.suggestsSignIn && SignUpField.Email !in problems) LinkButton("Sign in with this email", onSignIn)
    PeButton("Create account", viewModel::submit, busy = state.busy)
}

/** Nothing to agree to until it is known which versions are in force. */
@Composable
private fun Agreement(viewModel: SignUpViewModel, state: SignUpUiState, anchor: FieldAnchor?, onRead: (LegalSummary) -> Unit) {
    val problem = state.problems[SignUpField.Agreement]
    when (val documents = state.documents) {
        Loadable.Loading -> Column(Modifier.anchor(anchor)) {
            Loading()
            Problem(problem)
        }
        is Loadable.Failed -> Column(Modifier.anchor(anchor)) {
            Problem(problem ?: "The Terms couldn't load. ${documents.message}")
            LinkButton("Load the Terms again", viewModel::reload, enabled = !state.reloading)
        }
        is Loadable.Loaded -> Column {
            CheckRow("I agree to the Terms and Privacy Policy", state.agreed, viewModel::setAgreed, problem, anchor)
            documents.value.terms?.let { LinkButton("Read the Terms", { onRead(it) }) }
            documents.value.privacy?.let { LinkButton("Read the Privacy Policy", { onRead(it) }) }
        }
    }
}

/** A field whose value is chosen on another page. */
@Composable
fun ChoiceField(
    label: String,
    value: String?,
    placeholder: String,
    onClick: () -> Unit,
    problem: String? = null,
    anchor: FieldAnchor? = null,
) {
    Column(Modifier.fillMaxWidth().anchor(anchor)) {
        PeCard(
            Modifier.semantics(mergeDescendants = true) {
                contentDescription = "$label. ${value ?: "None selected"}"
                if (problem != null) error(problem)
            },
            onClick = onClick,
        ) {
            Text(label, style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurfaceVariant)
            Text(value ?: placeholder, style = MaterialTheme.typography.bodyLarge)
        }
        Problem(problem)
    }
}

class PickerSection<T>(val title: String, val items: List<T>)

/** One of a long list, found by typing. */
@Composable
fun <T> SearchPicker(
    title: String,
    prompt: String,
    noMatches: String,
    name: (T) -> String,
    sections: (String) -> List<PickerSection<T>>,
    onPick: (T) -> Unit,
    onBack: () -> Unit,
    isChosen: (T) -> Boolean = { false },
) = SubPage(title, onBack) { modifier ->
    var text by rememberSaveable { mutableStateOf("") }
    val shown = remember(text) { sections(text) }
    Column(modifier.imePadding()) {
        FormField(
            prompt, text, { text = it }, Modifier.padding(horizontal = 20.dp, vertical = 8.dp),
            keyboard = KeyboardOptions(autoCorrectEnabled = false, imeAction = ImeAction.Search),
        )
        if (shown.isEmpty()) Message("No matches", noMatches)
        LazyColumn(Modifier.weight(1f).fillMaxWidth()) {
            shown.forEach { section ->
                item {
                    Text(
                        section.title,
                        Modifier.padding(horizontal = 16.dp, vertical = 8.dp).semantics { heading() },
                        style = MaterialTheme.typography.labelLarge,
                    )
                }
                items(section.items) { item ->
                    val chosen = isChosen(item)
                    ListItem(
                        headlineContent = { Text(name(item)) },
                        trailingContent = if (chosen) { { Text("Chosen", style = MaterialTheme.typography.labelMedium) } } else null,
                        modifier = Modifier.heightIn(min = 48.dp).clickable(role = Role.Button) { onPick(item) },
                    )
                }
            }
        }
    }
}

@Composable
internal fun CountryPicker(chosen: Country?, onPick: (Country) -> Unit, onBack: () -> Unit) = SearchPicker(
    title = "Country of residence",
    prompt = "Search countries",
    noMatches = "No country has that name. Try other words.",
    name = Country::name,
    sections = { text -> Countries.sections(text, Locale.getDefault().country).map { PickerSection(it.title, it.countries) } },
    onPick = onPick,
    onBack = onBack,
    isChosen = { it == chosen },
)
