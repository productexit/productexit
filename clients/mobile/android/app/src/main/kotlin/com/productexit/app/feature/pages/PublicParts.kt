package com.productexit.app.feature.pages

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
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
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import com.productexit.app.feature.common.Badge
import com.productexit.app.feature.common.ConfirmDialog
import com.productexit.app.feature.common.ErrorText
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.LoadableContent
import com.productexit.app.feature.common.SubPage
import com.productexit.app.feature.common.Tone
import com.productexit.app.ui.LocalNavigator

/** A page about one loaded thing, which can be pulled down to load again. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun <T> RefreshablePage(
    state: Loadable<T>,
    onRefresh: () -> Unit,
    modifier: Modifier = Modifier,
    content: @Composable ColumnScope.(T) -> Unit,
) = LoadableContent(state, onRefresh, modifier) { value ->
    PullToRefreshBox((state as? Loadable.Loaded)?.refreshing == true, onRefresh, modifier) {
        ReadingColumn(Modifier.fillMaxSize()) {
            ErrorText((state as? Loadable.Loaded)?.refreshError?.let { "This may be out of date. $it" })
            content(value)
        }
    }
}

/** Text at a width that is comfortable to read. */
@Composable
fun ReadingColumn(modifier: Modifier = Modifier, content: @Composable ColumnScope.() -> Unit) {
    Box(modifier.verticalScroll(rememberScrollState()), Alignment.TopCenter) {
        Column(
            Modifier.widthIn(max = 680.dp).fillMaxWidth().padding(20.dp), Arrangement.spacedBy(16.dp), content = content,
        )
    }
}

/** A page whose Back asks first while [hasChanges]. */
@Composable
fun FormPage(title: String, hasChanges: Boolean, content: @Composable (Modifier) -> Unit) {
    val navigator = LocalNavigator.current
    var asking by remember { mutableStateOf(false) }
    BackHandler(hasChanges) { asking = true }
    SubPage(title, onBack = { if (hasChanges) asking = true else navigator.back() }, content = content)
    if (asking) {
        ConfirmDialog(
            "Leave without saving?", "What you typed won't be kept.", "Discard changes",
            onConfirm = {
                asking = false
                navigator.back()
            },
            onDismiss = { asking = false }, danger = true, dismiss = "Keep editing",
        )
    }
}

@Composable
fun PageTitle(title: String, modifier: Modifier = Modifier, subtitle: String? = null) {
    Column(modifier, Arrangement.spacedBy(8.dp)) {
        Text(title, Modifier.semantics { heading() }, style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.Bold)
        if (subtitle != null) Quiet(subtitle, large = true)
    }
}

/** Less important text. */
@Composable
fun Quiet(text: String, modifier: Modifier = Modifier, large: Boolean = false) = Text(
    text, modifier, MaterialTheme.colorScheme.onSurfaceVariant,
    style = if (large) MaterialTheme.typography.bodyLarge else MaterialTheme.typography.bodyMedium,
)

/** A label over a value. */
@Composable
fun Fact(label: String, value: String, modifier: Modifier = Modifier) {
    Column(modifier.semantics(mergeDescendants = true) {}) {
        Quiet(label)
        Text(value, style = MaterialTheme.typography.bodyLarge, fontWeight = FontWeight.Medium)
    }
}

@Composable
fun Tags(labels: List<String>, modifier: Modifier = Modifier, tone: Tone = Tone.Neutral) {
    if (labels.isEmpty()) return
    FlowRow(modifier, Arrangement.spacedBy(8.dp), Arrangement.spacedBy(8.dp)) { labels.forEach { Badge(it, tone) } }
}

@Composable
fun LinkButton(label: String, onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true) {
    TextButton(onClick, modifier.heightIn(min = 48.dp), enabled) { Text(label) }
}

/** Something went well. Read out by TalkBack when it appears. */
@Composable
fun SuccessText(text: String, modifier: Modifier = Modifier) = Text(
    text, modifier.semantics { liveRegion = LiveRegionMode.Polite }, MaterialTheme.colorScheme.primary, fontWeight = FontWeight.Medium,
)

@Composable
fun EmailField(label: String, value: String, onChange: (String) -> Unit, problem: String?, onSend: () -> Unit) {
    OutlinedTextField(
        value, onChange, Modifier.fillMaxWidth(),
        label = { Text(label) },
        singleLine = true,
        isError = problem != null,
        supportingText = problem?.let { { Text(it, Modifier.semantics { liveRegion = LiveRegionMode.Polite }) } },
        keyboardOptions = KeyboardOptions(
            KeyboardCapitalization.None, autoCorrectEnabled = false, keyboardType = KeyboardType.Email, imeAction = ImeAction.Send,
        ),
        keyboardActions = KeyboardActions(onSend = { onSend() }),
    )
}
