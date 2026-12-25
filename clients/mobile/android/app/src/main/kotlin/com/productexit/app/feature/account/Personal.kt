package com.productexit.app.feature.account

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.productexit.app.core.session.SessionState
import com.productexit.app.core.session.SignOutReason
import com.productexit.app.feature.auth.LeaveDialog
import com.productexit.app.feature.common.LocalCore
import com.productexit.app.feature.common.SectionTitle
import com.productexit.app.feature.common.SignedInOnly
import com.productexit.app.feature.common.SubPage
import com.productexit.app.model.User
import com.productexit.app.ui.LocalNavigator

/**
 * A page of one person's account. It closes when they sign out or somebody else signs in, and asks them to sign in
 * when a link opened it or their session ended.
 *
 * @param why what they need to sign in for.
 */
@Composable
internal fun Personal(title: String, why: String, content: @Composable (User, AccountApi) -> Unit) {
    val core = LocalCore.current
    val navigator = LocalNavigator.current
    val state by core.session.state.collectAsStateWithLifecycle()
    var opener by rememberSaveable { mutableStateOf<String?>(null) }
    val user = (state as? SessionState.SignedIn)?.user

    val hasGone = opener != null &&
        (if (user != null) user.id != opener else (state as? SessionState.SignedOut)?.reason == SignOutReason.Requested)
    if (hasGone) {
        LaunchedEffect(Unit) { navigator.back() }
        return
    }
    if (user == null) return SubPage(title) { SignedInOnly(why, it) {} }
    LaunchedEffect(user.id) { opener = user.id }
    content(user, remember(user.id) { AccountApi(core.session, core.api, user.id) })
}

/**
 * A page with something to lose.
 *
 * @param hasChanges Back asks first.
 * @param busy Back waits: they need to see what comes of it.
 */
@Composable
internal fun GuardedPage(
    title: String,
    hasChanges: Boolean = false,
    busy: Boolean = false,
    onBack: () -> Unit = LocalNavigator.current::back,
    actions: @Composable RowScope.() -> Unit = {},
    content: @Composable (Modifier) -> Unit,
) {
    var asks by rememberSaveable { mutableStateOf(false) }
    val back = {
        when {
            busy -> Unit
            hasChanges -> asks = true
            else -> onBack()
        }
    }
    BackHandler(hasChanges || busy, back)
    SubPage(title, back, actions, content = content)
    if (asks) LeaveDialog(onBack, { asks = false })
}

/** Rows that belong together, with a heading. */
@Composable
internal fun RowGroup(title: String? = null, content: @Composable ColumnScope.() -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        if (title != null) SectionTitle(title)
        Surface(
            Modifier.fillMaxWidth(), RoundedCornerShape(16.dp), MaterialTheme.colorScheme.surface,
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        ) { Column(content = content) }
    }
}
