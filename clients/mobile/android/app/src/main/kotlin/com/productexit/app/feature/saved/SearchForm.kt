package com.productexit.app.feature.saved

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.unit.dp
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import com.productexit.app.feature.browse.ListingFilter
import com.productexit.app.feature.common.Banner
import com.productexit.app.feature.common.ButtonKind
import com.productexit.app.feature.common.ConfirmDialog
import com.productexit.app.feature.common.ErrorText
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.SectionTitle
import com.productexit.app.feature.common.SignedInOnly
import com.productexit.app.feature.common.SubPage
import com.productexit.app.feature.common.Tone
import com.productexit.app.ui.AppLink
import com.productexit.app.ui.LocalNavigator
import com.productexit.app.ui.SavedPart
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class SearchFormState(
    val name: String,
    val frequency: AlertFrequency,
    val problems: SaveResult.Refused = SaveResult.Refused(),
    val working: Boolean = false,
    /** The server has it. */
    val saved: Boolean = false,
    /** Something typed or chosen would be lost by leaving. */
    val hasChanges: Boolean = false,
)

/** Saves [filter] as a new search, or renames [editing] and changes how often it emails. */
class SearchFormViewModel(
    private val searches: SavedSearches,
    private val person: String,
    private val firstName: String,
    private val firstFrequency: AlertFrequency,
    private val filter: ListingFilter?,
    private val editing: SavedSearch?,
    private val saved: SavedStateHandle = SavedStateHandle(),
) : ViewModel() {
    val isNew = editing == null

    private val _state = MutableStateFlow(
        SearchFormState(
            name = saved[NAME] ?: firstName,
            frequency = AlertFrequency.entries.firstOrNull { it.wire == saved.get<String>(FREQUENCY) } ?: firstFrequency,
        ).marked(),
    )
    val state: StateFlow<SearchFormState> = _state.asStateFlow()

    fun setName(name: String) {
        saved[NAME] = name
        _state.update { it.copy(name = name, problems = it.problems.copy(name = null)).marked() }
    }

    fun setFrequency(frequency: AlertFrequency) {
        saved[FREQUENCY] = frequency.wire
        _state.update { it.copy(frequency = frequency, problems = it.problems.copy(frequency = null)).marked() }
    }

    fun save() {
        val now = _state.value
        if (now.working || now.saved) return
        _state.update { it.copy(working = true, problems = SaveResult.Refused()) }
        viewModelScope.launch {
            val result = searches.save(person, now.name, now.frequency, filter, editing)
            _state.update {
                when (result) {
                    is SaveResult.Saved -> it.copy(working = false, saved = true, hasChanges = false)
                    is SaveResult.Refused -> it.copy(working = false, problems = result)
                }
            }
        }
    }

    private fun SearchFormState.marked() = copy(hasChanges = !saved && (name != firstName || frequency != firstFrequency))

    private companion object {
        const val NAME = "name"
        const val FREQUENCY = "frequency"
    }
}

@Composable
fun SearchFormScreen(person: String, viewModel: SearchFormViewModel) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val navigator = LocalNavigator.current
    var asking by rememberSaveable { mutableStateOf(false) }
    val leave = { if (state.hasChanges) asking = true else navigator.back() }
    BackHandler(state.hasChanges) { asking = true }

    SubPage(if (viewModel.isNew) "Save this search" else "Edit saved search", onBack = leave) { modifier ->
        SignedInOnly("Sign in to save searches.", modifier) { user ->
            if (user.id != person) {
                // Somebody else's form.
                LaunchedEffect(Unit) { navigator.back() }
            } else if (!state.saved) {
                FormColumn(modifier) { Fields(state, viewModel) }
            } else if (viewModel.isNew) {
                FormColumn(modifier) {
                    Banner(
                        "It's in Saved, under Searches, where you can change how often we email you.",
                        Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                        Tone.Good,
                        title = "Saved. We'll tell you when a new listing matches.",
                    )
                    PeButton("Done", navigator::back)
                    PeButton("Your saved searches", { navigator.open(AppLink.Saved(SavedPart.Searches)) }, kind = ButtonKind.Outline)
                }
            } else {
                LaunchedEffect(Unit) { navigator.back() }
            }
        }
    }
    if (asking) {
        ConfirmDialog(
            "Discard your changes?", "What you changed here won't be saved.", "Discard changes",
            onConfirm = {
                asking = false
                navigator.back()
            },
            onDismiss = { asking = false }, danger = true, dismiss = "Keep editing",
        )
    }
}

@Composable
private fun Fields(state: SearchFormState, viewModel: SearchFormViewModel) {
    OutlinedTextField(
        state.name,
        viewModel::setName,
        Modifier.fillMaxWidth(),
        label = { Text("Name") },
        isError = state.problems.name != null,
        supportingText = state.problems.name?.let { { Text(it, Modifier.semantics { liveRegion = LiveRegionMode.Polite }) } },
        keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences, imeAction = ImeAction.Done),
        maxLines = 4,
    )
    Column {
        SectionTitle("Email me")
        Column(Modifier.selectableGroup()) {
            AlertFrequency.choices.forEach { choice ->
                Row(
                    Modifier.fillMaxWidth().heightIn(min = 48.dp)
                        .selectable(choice == state.frequency, role = Role.RadioButton) { viewModel.setFrequency(choice) },
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    RadioButton(choice == state.frequency, onClick = null)
                    Text(choice.label, Modifier.padding(start = 12.dp))
                }
            }
        }
        ErrorText(state.problems.frequency)
    }
    ErrorText(state.problems.notice)
    PeButton(if (viewModel.isNew) "Save search" else "Save changes", viewModel::save, busy = state.working)
}
