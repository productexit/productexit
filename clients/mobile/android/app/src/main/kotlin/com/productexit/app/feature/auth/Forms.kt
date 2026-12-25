package com.productexit.app.feature.auth

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.relocation.BringIntoViewRequester
import androidx.compose.foundation.relocation.bringIntoViewRequester
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.CheckCircle
import androidx.compose.material3.Checkbox
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.autofill.ContentType
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentType
import androidx.compose.ui.semantics.error
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import com.productexit.app.feature.common.Banner
import com.productexit.app.feature.common.Tone

// What the account's forms are made of.

/** Where a field is, to go to it when it needs fixing. */
class FieldAnchor {
    internal val focus = FocusRequester()
    internal val place = BringIntoViewRequester()

    suspend fun show() {
        // Not everything can take the focus on a touch screen. Then it is only scrolled to, and its problem read out.
        runCatching { focus.requestFocus() }
        place.bringIntoView()
    }
}

fun Modifier.anchor(anchor: FieldAnchor?): Modifier =
    if (anchor == null) this else bringIntoViewRequester(anchor.place).focusRequester(anchor.focus)

@Composable
fun <F> rememberAnchors(fields: List<F>): Map<F, FieldAnchor> = remember { fields.associateWith { FieldAnchor() } }

/** Goes to [field] after each failed try. [attempt] counts them. */
@Composable
fun <F> GoToProblem(attempt: Int, field: F?, anchors: Map<F, FieldAnchor>) {
    var seen by rememberSaveable { mutableIntStateOf(attempt) }
    LaunchedEffect(attempt) {
        if (attempt == seen) return@LaunchedEffect // a rotation
        seen = attempt
        field?.let { anchors[it] }?.show()
    }
}

@Composable
fun FormField(
    label: String,
    value: String,
    onChange: (String) -> Unit,
    modifier: Modifier = Modifier,
    hint: String? = null,
    problem: String? = null,
    anchor: FieldAnchor? = null,
    autofill: ContentType? = null,
    singleLine: Boolean = true,
    minLines: Int = 1,
    prefix: String? = null,
    enabled: Boolean = true,
    keyboard: KeyboardOptions = KeyboardOptions.Default,
    transformation: VisualTransformation = VisualTransformation.None,
    onDone: (() -> Unit)? = null,
) {
    val under = problem ?: hint
    OutlinedTextField(
        value = value,
        onValueChange = onChange,
        label = { Text(label) },
        prefix = prefix?.let { { Text(it) } },
        supportingText = under?.let { { Text(it) } },
        isError = problem != null,
        enabled = enabled,
        singleLine = singleLine,
        minLines = minLines,
        keyboardOptions = keyboard,
        keyboardActions = onDone?.let { done -> KeyboardActions(onDone = { done() }, onSend = { done() }) } ?: KeyboardActions.Default,
        visualTransformation = transformation,
        modifier = modifier.fillMaxWidth().anchor(anchor).semantics {
            if (problem != null) error(problem)
            if (autofill != null) contentType = autofill
        },
    )
}

@Composable
fun EmailField(
    value: String,
    onChange: (String) -> Unit,
    label: String = "Email",
    problem: String? = null,
    hint: String? = null,
    anchor: FieldAnchor? = null,
    action: ImeAction = ImeAction.Next,
    onDone: (() -> Unit)? = null,
) = FormField(
    label, value, onChange, problem = problem, hint = hint, anchor = anchor, autofill = ContentType.Username,
    keyboard = KeyboardOptions(KeyboardCapitalization.None, autoCorrectEnabled = false, keyboardType = KeyboardType.Email, imeAction = action),
    onDone = onDone,
)

/** What is typed is never saved state: hold it in a ViewModel, in memory. */
@Composable
fun PasswordField(
    label: String,
    value: String,
    onChange: (String) -> Unit,
    problem: String? = null,
    hint: String? = null,
    anchor: FieldAnchor? = null,
    isNew: Boolean = false,
    action: ImeAction = ImeAction.Done,
    onDone: (() -> Unit)? = null,
) = FormField(
    label, value, onChange, problem = problem, hint = hint, anchor = anchor,
    autofill = if (isNew) ContentType.NewPassword else ContentType.Password,
    keyboard = KeyboardOptions(KeyboardCapitalization.None, autoCorrectEnabled = false, keyboardType = KeyboardType.Password, imeAction = action),
    transformation = PasswordVisualTransformation(),
    onDone = onDone,
)

/** A code from an authenticator app, or a recovery code. */
@Composable
fun CodeField(
    recovery: Boolean,
    value: String,
    onChange: (String) -> Unit,
    problem: String? = null,
    anchor: FieldAnchor? = null,
    onDone: () -> Unit,
) = FormField(
    if (recovery) "Recovery code" else "Six-digit code", value, onChange, problem = problem, anchor = anchor,
    autofill = if (recovery) null else ContentType.SmsOtpCode,
    keyboard = KeyboardOptions(
        capitalization = if (recovery) KeyboardCapitalization.Characters else KeyboardCapitalization.None,
        autoCorrectEnabled = false,
        keyboardType = if (recovery) KeyboardType.Text else KeyboardType.Number,
        imeAction = ImeAction.Done,
    ),
    onDone = onDone,
)

/** A box to tick, with its words as part of the target. */
@Composable
fun CheckRow(text: String, checked: Boolean, onChange: (Boolean) -> Unit, problem: String? = null, anchor: FieldAnchor? = null) {
    Column(Modifier.fillMaxWidth().anchor(anchor)) {
        Row(
            Modifier.fillMaxWidth().heightIn(min = 48.dp).toggleable(checked, role = Role.Checkbox, onValueChange = onChange),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Checkbox(checked, onCheckedChange = null)
            Text(text, Modifier.weight(1f), style = MaterialTheme.typography.bodyLarge)
        }
        Problem(problem)
    }
}

/** What is wrong with the thing above it. */
@Composable
fun Problem(text: String?) {
    if (text == null) return
    Text(
        text,
        Modifier.semantics { liveRegion = LiveRegionMode.Polite },
        color = MaterialTheme.colorScheme.error,
        style = MaterialTheme.typography.bodyMedium,
    )
}

/** What went wrong with the whole form. Read out when it appears. */
@Composable
fun Notice(text: String?) {
    if (text != null) Banner(text, Modifier.semantics { liveRegion = LiveRegionMode.Polite }, Tone.Bad)
}

/** Something worked. */
@Composable
fun Success(text: String?) {
    if (text == null) return
    Row(
        Modifier.semantics(mergeDescendants = true) { liveRegion = LiveRegionMode.Polite },
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Icon(Icons.Rounded.CheckCircle, null, tint = MaterialTheme.colorScheme.primary)
        Text(text, style = MaterialTheme.typography.bodyMedium)
    }
}

/** The words at the top of a form. */
@Composable
fun Intro(title: String, text: String? = null) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(
            title, Modifier.semantics { heading() },
            style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold,
        )
        if (text != null) Muted(text)
    }
}

@Composable
fun Muted(text: String, modifier: Modifier = Modifier) =
    Text(text, modifier, color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodyMedium)

@Composable
fun LinkButton(text: String, onClick: () -> Unit, enabled: Boolean = true) =
    TextButton(onClick, Modifier.heightIn(min = 48.dp).padding(0.dp), enabled = enabled) { Text(text) }
