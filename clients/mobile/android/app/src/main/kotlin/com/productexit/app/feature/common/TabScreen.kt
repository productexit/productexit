package com.productexit.app.feature.common

import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.AccountCircle
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.productexit.app.core.Core
import com.productexit.app.core.session.SessionState
import com.productexit.app.model.User
import com.productexit.app.ui.AccountRoute
import com.productexit.app.ui.LocalNavigator

/** What every feature is built from, for shared components such as the account button. */
val LocalCore = staticCompositionLocalOf<Core> { error("No Core") }

/** A tab's first screen: its title, and the account behind the photo. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TabScreen(title: String, actions: @Composable RowScope.() -> Unit = {}, content: @Composable (Modifier) -> Unit) {
    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text(title, Modifier.semantics { heading() }, fontWeight = FontWeight.Bold) },
                actions = {
                    Row(Modifier.padding(end = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                        actions()
                        AccountButton()
                    }
                },
            )
        },
    ) { padding -> content(Modifier.fillMaxSize().padding(padding)) }
}

@Composable
fun AccountButton() {
    val core = LocalCore.current
    val navigator = LocalNavigator.current
    val state by core.session.state.collectAsStateWithLifecycle()
    IconButton({ navigator.go(AccountRoute) }, Modifier.semantics { contentDescription = "Account" }) {
        when (val now = state) {
            is SessionState.SignedIn -> Avatar(now.user.displayName, core.imageUrl(now.user.avatarUrl), 32.dp)
            else -> Icon(Icons.Rounded.AccountCircle, contentDescription = null)
        }
    }
}

/** [SignInRequired] wired to the app: content for the signed-in person, and everyone else how to get there. */
@Composable
fun SignedInOnly(why: String, modifier: Modifier = Modifier, content: @Composable (User) -> Unit) {
    val core = LocalCore.current
    val navigator = LocalNavigator.current
    val state by core.session.state.collectAsStateWithLifecycle()
    SignInRequired(state, why, navigator::signIn, core.session::restore, modifier, content)
}
