package com.productexit.app.feature.listing

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Checkbox
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.error
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.LifecycleResumeEffect
import com.productexit.app.feature.common.Banner
import com.productexit.app.feature.common.ButtonKind
import com.productexit.app.feature.common.ConfirmDialog
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.SubPage
import com.productexit.app.feature.common.Tone
import com.productexit.app.feature.offers.RequirementAction
import com.productexit.app.feature.offers.Requirements
import com.productexit.app.ui.IdentityRoute
import com.productexit.app.ui.LocalNavigator
import com.productexit.app.ui.ProofOfFundsRoute

// What the forms of a listing and its offers share.

/**
 * A form of its own page. Leaving asks first when something typed would be lost.
 * @param busy something is being sent. Leaving would cancel it and never say whether it arrived, so Back waits.
 */
@Composable
fun FormPage(
    title: String,
    hasEntries: Boolean,
    busy: Boolean,
    discard: String = "",
    keep: String = "Keep editing",
    content: @Composable (Modifier) -> Unit,
) {
    val navigator = LocalNavigator.current
    var asking by remember { mutableStateOf(false) }
    val leave = {
        when {
            busy -> Unit
            hasEntries -> asking = true
            else -> navigator.back()
        }
    }
    BackHandler(enabled = busy || hasEntries, onBack = leave)
    SubPage(title, onBack = leave, content = content)
    if (asking) {
        ConfirmDialog(
            discard, "What you entered won't be kept.", "Discard",
            onConfirm = {
                asking = false
                navigator.back()
            },
            onDismiss = { asking = false }, danger = true, dismiss = keep,
        )
    }
}

/** What was done, and the way back. */
@Composable
fun DonePage(text: String, modifier: Modifier, content: @Composable ColumnScope.() -> Unit = {}) {
    val navigator = LocalNavigator.current
    FormColumn(modifier) {
        Banner(text, Modifier.announced(), Tone.Good)
        content()
        PeButton("Done", navigator::back)
    }
}

/** Read out by TalkBack when it appears or changes. */
fun Modifier.announced() = semantics { liveRegion = LiveRegionMode.Polite }

/** @param hint what to enter, until something is wrong with it */
@Composable
fun Field(
    label: String,
    value: String,
    onChange: (String) -> Unit,
    hint: String? = null,
    problem: String? = null,
    lines: Int = 1,
    keyboard: KeyboardType = KeyboardType.Text,
    placeholder: String? = null,
    prefix: String? = null,
    enabled: Boolean = true,
) = OutlinedTextField(
    value = value,
    onValueChange = onChange,
    label = { Text(label) },
    placeholder = placeholder?.let { { Text(it) } },
    prefix = prefix?.let { { Text(it) } },
    supportingText = (problem ?: hint)?.let { { Text(it, if (problem != null) Modifier.announced() else Modifier) } },
    isError = problem != null,
    enabled = enabled,
    singleLine = lines == 1,
    minLines = lines,
    maxLines = if (lines == 1) 1 else 10,
    keyboardOptions = KeyboardOptions(keyboardType = keyboard),
    modifier = Modifier.fillMaxWidth().semantics { if (problem != null) error(problem) },
)

@Composable
fun CheckRow(text: String, checked: Boolean, onChange: (Boolean) -> Unit, problem: String? = null, enabled: Boolean = true) {
    Column {
        Row(
            Modifier.fillMaxWidth().heightIn(min = 48.dp).toggleable(checked, enabled, Role.Checkbox, onValueChange = onChange)
                .semantics { if (problem != null) error(problem) },
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Checkbox(checked, onCheckedChange = null, enabled = enabled)
            Text(text, style = MaterialTheme.typography.bodyMedium)
        }
        Problem(problem)
    }
}

/** One of a few. */
@Composable
fun <T> Choice(title: String, options: List<Pair<T, String>>, chosen: T, onChoose: (T) -> Unit, problem: String? = null) {
    Column(Modifier.selectableGroup()) {
        Text(title, Modifier.semantics { heading() }, style = MaterialTheme.typography.titleSmall)
        options.forEach { (value, label) ->
            Row(
                Modifier.fillMaxWidth().heightIn(min = 48.dp).selectable(value == chosen, role = Role.RadioButton) { onChoose(value) },
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                RadioButton(value == chosen, onClick = null)
                Text(label, style = MaterialTheme.typography.bodyMedium)
            }
        }
        Problem(problem)
    }
}

@Composable
fun Problem(text: String?) {
    if (text != null) Text(text, Modifier.announced(), MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
}

@Composable
fun LinkButton(label: String, onClick: () -> Unit, modifier: Modifier = Modifier) =
    TextButton(onClick, modifier.heightIn(min = 48.dp)) { Text(label) }

@Composable
fun ColumnScope.NoticeText(text: String?) {
    if (text != null) Banner(text, Modifier.announced(), Tone.Bad)
}

/** What the seller asks of buyers that this one hasn't got, and where to get it. */
@Composable
fun RequirementsNotice(requirements: Requirements?) {
    if (requirements == null) return
    val navigator = LocalNavigator.current
    Banner(listOfNotNull(requirements.message, requirements.afterwards).joinToString(" "), Modifier.announced(), Tone.Amber)
    requirements.actions.forEach { action ->
        PeButton(
            action.title,
            {
                navigator.go(
                    when (action) {
                        RequirementAction.VerifyIdentity -> IdentityRoute
                        RequirementAction.AddProofOfFunds -> ProofOfFundsRoute
                    },
                )
            },
            kind = ButtonKind.Outline,
        )
    }
}

/** The button that sends a form, or asks again whether what was sent arrived. */
@Composable
fun SendButton(label: String, status: SendStatus, onSend: () -> Unit, onCheck: () -> Unit) =
    if (status == SendStatus.Unconfirmed) PeButton("Check again", onCheck) else PeButton(label, onSend, busy = status.isWorking)

@Composable
fun Ask(confirmation: Confirmation?, onConfirm: () -> Unit, onDismiss: () -> Unit, dismiss: String = "Keep editing", danger: Boolean = false) {
    if (confirmation != null) {
        ConfirmDialog(confirmation.title, confirmation.message, confirmation.button, onConfirm, onDismiss, danger, dismiss)
    }
}

/** Runs [action] each time the screen is looked at again: back from another page, or from another app. */
@Composable
fun OnReturn(action: () -> Unit) {
    // Kept with the back stack entry, because the screen itself is dropped while another covers it.
    var seen by rememberSaveable { mutableStateOf(false) }
    LifecycleResumeEffect(Unit) {
        if (seen) action()
        seen = true
        onPauseOrDispose {}
    }
}

/** Gives a file that is [ready] to another app, once. */
@Composable
fun ShowFile(ready: ReadyFile?, show: (ReadyFile) -> Boolean, onShown: (worked: Boolean) -> Unit) {
    LaunchedEffect(ready) { if (ready != null) onShown(show(ready)) }
}

/** Pads what isn't a form the same way. */
val pagePadding = 20.dp

@Composable
fun Gap(content: @Composable ColumnScope.() -> Unit) =
    Column(Modifier.fillMaxWidth().padding(vertical = 2.dp), verticalArrangement = Arrangement.spacedBy(12.dp), content = content)
