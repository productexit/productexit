package com.productexit.app.feature.auth

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import com.productexit.app.feature.common.Action
import com.productexit.app.feature.common.Banner
import com.productexit.app.feature.common.BotCheckView
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.PeButton

/** @param reason why they are asked, when it isn't their own idea, or why they were signed out. */
@Composable
internal fun PasswordStep(
    viewModel: SignInViewModel,
    state: SignInUiState,
    email: String,
    onEmail: (String) -> Unit,
    reason: String?,
    siteUrl: String,
    onForgot: () -> Unit,
    onSignUp: () -> Unit,
    modifier: Modifier,
    /** Tries the saved sign-in again. Null unless there is one and the server couldn't be reached. */
    offline: (() -> Unit)? = null,
) {
    // Only in memory: saved state is written to disk.
    var password by remember { mutableStateOf("") }
    val submit = { viewModel.submitPassword(email, password) }

    FormColumn(modifier) {
        Intro("Welcome back", "Buy and sell software businesses.")
        if (reason != null) Banner(reason, Modifier.semantics { liveRegion = LiveRegionMode.Polite })
        if (offline != null) {
            Banner(
                "You're still signed in, but Product Exit can't be reached. Check your connection.",
                title = "You're offline", action = Action("Try again", offline),
            )
        }
        EmailField(email, onEmail)
        PasswordField("Password", password, { password = it }, onDone = submit)
        viewModel.botCheck?.let { BotCheckView(it, siteUrl, onRetryLoad = viewModel::loadBotCheck) }
        Notice(state.error)
        PeButton("Sign in", submit, busy = state.busy)
        LinkButton("Forgot password?", onForgot, enabled = !state.busy)
        LinkButton("New here? Create an account", onSignUp, enabled = !state.busy)
    }
}

@Composable
internal fun SecondFactorStep(viewModel: SignInViewModel, state: SignInUiState, reason: String?, modifier: Modifier) {
    val recovery = state.useRecoveryCode
    var code by remember(recovery) { mutableStateOf("") }
    val anchor = remember { FieldAnchor() }
    LaunchedEffect(recovery) { anchor.show() }
    val submit = { viewModel.submitCode(code) }

    FormColumn(modifier) {
        if (reason != null) Banner(reason, Modifier.semantics { liveRegion = LiveRegionMode.Polite })
        Muted(if (recovery) "Enter one of the recovery codes you saved." else "Enter the code from your authenticator app.")
        CodeField(recovery, code, { code = it }, anchor = anchor, onDone = submit)
        Notice(state.error)
        PeButton("Continue", submit, busy = state.busy)
        LinkButton(
            if (recovery) "Use an authenticator code" else "Use a recovery code",
            { viewModel.useRecoveryCode(!recovery) }, enabled = !state.busy,
        )
    }
}
