package com.productexit.app.feature.auth

import androidx.compose.runtime.remember
import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import com.productexit.app.core.Core
import com.productexit.app.core.session.SessionState
import com.productexit.app.ui.ForgotPasswordRoute
import com.productexit.app.ui.SignInRoute
import com.productexit.app.ui.SignUpRoute
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.filterIsInstance
import kotlinx.coroutines.launch
import kotlinx.coroutines.plus

class AuthModule(val core: Core) {
    /** For what the account needs over every screen. On the main thread. */
    internal val scope: CoroutineScope = core.scope + Dispatchers.Main.immediate
    val prompt = SignInPrompt()
    val notices = AccountNotices(core.session, core.api, prompt, scope)

    /** What to say to someone who was signed out by deleting their account. Only in memory, and gone at the next sign-in. */
    val farewell = MutableStateFlow<String?>(null)

    init {
        notices.start()
        scope.launch { core.session.state.filterIsInstance<SessionState.SignedIn>().collect { farewell.value = null } }
    }

    /** Confirms the address with the token of an emailed link, signing in first if need be. */
    fun confirmEmail(token: String) {
        scope.launch { notices.confirmation.openLink(token) }
    }
}

fun NavGraphBuilder.authGraph(module: AuthModule) {
    composable<SignInRoute> { SignInFlow(module, SignInPage.SignIn) }
    composable<SignUpRoute> { SignInFlow(module, SignInPage.SignUp) }
    composable<ForgotPasswordRoute> {
        // Someone who is signed in only wants the email.
        val address = remember { module.core.user?.email }
        if (address != null) ForgotPasswordScreen(module, address) else SignInFlow(module, SignInPage.ForgotPassword)
    }
}
