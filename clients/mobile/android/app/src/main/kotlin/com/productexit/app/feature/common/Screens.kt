package com.productexit.app.feature.common

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.productexit.app.core.session.SessionState
import com.productexit.app.model.User
import com.productexit.app.ui.LocalNavigator

/** A button under a [Message]. */
class Action(val label: String, val onClick: () -> Unit)

/** A title bar over a page. Apply the padding it passes down. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TitledScreen(
    title: String,
    navigationIcon: @Composable () -> Unit = {},
    actions: @Composable RowScope.() -> Unit = {},
    bottomBar: @Composable () -> Unit = {},
    content: @Composable (Modifier) -> Unit,
) {
    Scaffold(
        bottomBar = bottomBar,
        topBar = {
            TopAppBar(
                title = { Text(title, Modifier.semantics { heading() }, maxLines = 1, overflow = TextOverflow.Ellipsis) },
                navigationIcon = navigationIcon,
                actions = actions,
            )
        },
    ) { padding -> content(Modifier.fillMaxSize().padding(padding)) }
}

/** The empty, error and placeholder states: a sentence or two, and what to do next. */
@Composable
fun Message(
    title: String,
    text: String,
    modifier: Modifier = Modifier,
    primary: Action? = null,
    secondary: Action? = null,
) {
    Column(
        modifier.padding(horizontal = 32.dp, vertical = 24.dp),
        verticalArrangement = Arrangement.Center,
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Text(title, style = MaterialTheme.typography.titleLarge, textAlign = TextAlign.Center, modifier = Modifier.semantics { heading() })
        Text(
            text,
            style = MaterialTheme.typography.bodyLarge,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            textAlign = TextAlign.Center,
            modifier = Modifier.padding(top = 8.dp).widthIn(max = 420.dp),
        )
        if (primary != null) {
            Button(primary.onClick, Modifier.padding(top = 20.dp).heightIn(min = 48.dp)) { Text(primary.label) }
        }
        if (secondary != null) {
            TextButton(secondary.onClick, Modifier.padding(top = 4.dp).heightIn(min = 48.dp)) { Text(secondary.label) }
        }
    }
}

@Composable
fun Loading(modifier: Modifier = Modifier) {
    Box(modifier, contentAlignment = Alignment.Center) {
        CircularProgressIndicator(Modifier.semantics { contentDescription = "Loading" })
    }
}

/** Shows [content] to a signed-in person, and everyone else how to get there. */
@Composable
fun SignInRequired(
    state: SessionState,
    why: String,
    onSignIn: () -> Unit,
    onRetry: () -> Unit,
    modifier: Modifier = Modifier,
    content: @Composable (User) -> Unit,
) {
    val centered = modifier.verticalScroll(rememberScrollState())
    when (state) {
        SessionState.Restoring -> Loading(modifier)
        SessionState.Offline -> Message(
            title = "You're offline",
            text = "You're still signed in, but Product Exit can't be reached. Check your connection.",
            primary = Action("Try again", onRetry),
            secondary = Action("Sign in again", onSignIn),
            modifier = centered,
        )
        is SessionState.SignedOut -> Message(
            title = "Sign in to Product Exit",
            text = state.reason.message() ?: why,
            primary = Action("Sign in", onSignIn),
            modifier = centered,
        )
        is SessionState.SignedIn -> content(state.user)
    }
}

/** A page opened from another: a title and a Back button. */
@Composable
fun SubPage(
    title: String,
    onBack: () -> Unit = LocalNavigator.current::back,
    actions: @Composable RowScope.() -> Unit = {},
    bottomBar: @Composable () -> Unit = {},
    content: @Composable (Modifier) -> Unit,
) = TitledScreen(title, { BackButton(onBack) }, actions, bottomBar, content)

@Composable
fun BackButton(onBack: () -> Unit) {
    IconButton(onBack) { Icon(Icons.AutoMirrored.Rounded.ArrowBack, "Back") }
}

/** What a screen that loads one thing shows. */
sealed interface Loadable<out T> {
    data object Loading : Loadable<Nothing>
    data class Failed(val message: String, val gone: Boolean = false) : Loadable<Nothing>

    /** @param refreshError a later load failed: what was there stays, with this beside it. */
    data class Loaded<T>(val value: T, val refreshing: Boolean = false, val refreshError: String? = null) : Loadable<T>
}

/** Loading, an error with Try again, or the content. */
@Composable
fun <T> LoadableContent(
    state: Loadable<T>,
    onRetry: () -> Unit,
    modifier: Modifier = Modifier,
    errorTitle: String = "This didn't load",
    content: @Composable (T) -> Unit,
) = when (state) {
    Loadable.Loading -> Loading(modifier.fillMaxSize())
    is Loadable.Failed -> Message(
        title = if (state.gone) "Not found" else errorTitle,
        text = state.message,
        primary = if (state.gone) null else Action("Try again", onRetry),
        modifier = modifier.fillMaxSize().verticalScroll(rememberScrollState()),
    )
    is Loadable.Loaded -> content(state.value)
}

/** Stands in for a screen another branch is building. Gone before the release: `ParityTest` fails while it is used. */
@Composable
fun Stub(name: String) = SubPage(name) { Message(name, name, it) }
