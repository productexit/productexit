package com.productexit.app.feature.auth

import androidx.activity.compose.BackHandler
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.createSavedStateHandle
import androidx.lifecycle.viewmodel.compose.viewModel
import com.productexit.app.core.session.SessionState
import com.productexit.app.feature.account.LegalApi
import com.productexit.app.feature.account.LegalVersionRoute
import com.productexit.app.feature.account.legalKind
import com.productexit.app.feature.common.BotCheck
import com.productexit.app.feature.common.BotCheckAction
import com.productexit.app.feature.common.ConfirmDialog
import com.productexit.app.feature.common.Loading
import com.productexit.app.feature.common.SubPage
import com.productexit.app.feature.common.message
import com.productexit.app.ui.LocalNavigator
import kotlinx.serialization.Serializable

@Serializable
enum class SignInPage { SignIn, SignUp, ForgotPassword }

/**
 * Which page of getting in is open: signing in, a new account, or a password reset. They are one screen, so that
 * leaving it is one thing, and what was typed goes along from one to the next.
 */
class SignInFlowViewModel(private val start: SignInPage, private val saved: SavedStateHandle) : ViewModel() {
    var page by mutableStateOf(saved.get<String>(PAGE)?.let(SignInPage::valueOf) ?: start)
        private set
    var choosingCountry by mutableStateOf(false)

    /** Why they are asked to sign in, when it isn't their own idea. */
    var reason by mutableStateOf<String?>(null)
        private set

    private var hasLeft = false
    private var asked = 0

    fun show(next: SignInPage) {
        saved[PAGE] = next.name
        choosingCountry = false
        page = next
    }

    /** Turns to the sign-in form and says why. Not while a request runs: call it again when that has ended. */
    fun take(ask: SignInPrompt.Ask?, busy: Boolean): Boolean {
        if (ask == null || busy || ask.number == asked) return false
        asked = ask.number
        reason = ask.reason
        show(SignInPage.SignIn)
        return true
    }

    /** Whether Back went to another page. False means that it leaves. */
    fun back(): Boolean {
        when {
            choosingCountry -> choosingCountry = false
            page != start -> show(start)
            else -> return false
        }
        return true
    }

    /** True once: whoever waits for the sign-in hears one answer. */
    fun leave(): Boolean = !hasLeft.also { hasLeft = true }

    private companion object {
        const val PAGE = "page"
    }
}

@Composable
internal fun SignInFlow(module: AuthModule, start: SignInPage) {
    val core = module.core
    val navigator = LocalNavigator.current
    val session by core.session.state.collectAsStateWithLifecycle()
    val flow = viewModel { SignInFlowViewModel(start, createSavedStateHandle()) }
    val signIn = viewModel { SignInViewModel(core.session, BotCheck(BotCheckAction.Login, core.settings::botCheckKey)) }
    val signUp = viewModel {
        SignUpViewModel(
            core.session, BotCheck(BotCheckAction.Signup, core.settings::botCheckKey), createSavedStateHandle(), LegalApi(core.api)::current,
        )
    }
    val reset = viewModel { PasswordResetViewModel(core.api) }
    val signInState by signIn.state.collectAsStateWithLifecycle()
    val resetState by reset.state.collectAsStateWithLifecycle()
    val ask by module.prompt.ask.collectAsStateWithLifecycle()
    val farewell by module.farewell.collectAsStateWithLifecycle()
    val busy = signInState.busy || signUp.state.busy
    var asksToLeave by rememberSaveable { mutableStateOf(false) }

    fun leave(signedIn: Boolean) {
        if (!flow.leave()) return
        module.prompt.clear()
        navigator.back()
        // After the screen has gone, so that what they came to do opens where they were.
        navigator.signInClosed(signedIn)
    }

    fun back() {
        when {
            busy -> Unit
            flow.page == SignInPage.SignIn && signInState.step == SignInStep.SecondFactor -> signIn.backToPassword()
            flow.back() -> Unit
            flow.page == SignInPage.SignUp && signUp.state.hasEntries -> asksToLeave = true
            else -> leave(signedIn = false)
        }
    }

    DisposableEffect(module) {
        module.prompt.isShowing = true
        onDispose { module.prompt.isShowing = false }
    }
    LaunchedEffect(session) { if (session is SessionState.SignedIn) leave(signedIn = true) }
    LaunchedEffect(ask, busy) { if (flow.take(ask, busy)) reset.startAgain() }
    BackHandler { back() }

    if (flow.choosingCountry) {
        val pick = { country: Country ->
            signUp.setCountry(country)
            flow.choosingCountry = false
        }
        return CountryPicker(signUp.state.country, pick, ::back)
    }

    val title = when (flow.page) {
        SignInPage.SignIn -> if (signInState.step == SignInStep.SecondFactor) "Two-factor code" else "Sign in"
        SignInPage.SignUp -> "Create account"
        SignInPage.ForgotPassword -> "Reset password"
    }
    SubPage(title, ::back) { modifier ->
        if (session == SessionState.Restoring && !busy) {
            // They tapped before the app knew whether they are signed in. If they are, this closes by itself.
            Loading(modifier)
            return@SubPage
        }
        when (flow.page) {
            SignInPage.SignIn -> if (signInState.step == SignInStep.SecondFactor) {
                SecondFactorStep(signIn, signInState, flow.reason, modifier)
            } else {
                val signedOut = (session as? SessionState.SignedOut)?.reason.message()
                PasswordStep(
                    signIn, signInState, signUp.state.email, signUp::setEmail, flow.reason ?: farewell ?: signedOut, core.siteUrl,
                    onForgot = { flow.show(SignInPage.ForgotPassword) }, onSignUp = { flow.show(SignInPage.SignUp) },
                    modifier = modifier,
                    offline = if (session == SessionState.Offline) core.session::restore else null,
                )
            }
            SignInPage.SignUp -> SignUpPage(
                signUp, core.siteUrl,
                onChooseCountry = { flow.choosingCountry = true },
                // The version they are asked to agree to, even if a newer one starts meanwhile.
                onRead = { document -> legalKind(document.kind)?.let { navigator.go(LegalVersionRoute(it, document.version)) } },
                onSignIn = { flow.show(SignInPage.SignIn) },
                modifier = modifier,
            )
            SignInPage.ForgotPassword -> ForgotPasswordPage(
                reset, signUp.state.email, signUp::setEmail, "Back to sign in",
                onDone = {
                    reset.startAgain()
                    flow.show(SignInPage.SignIn)
                },
                modifier = modifier,
            )
        }
    }
    if (asksToLeave) {
        LeaveDialog(onLeave = { leave(signedIn = false) }, onStay = { asksToLeave = false }, title = "Leave without creating an account?")
    }
}

/** Before what they typed is lost. */
@Composable
fun LeaveDialog(onLeave: () -> Unit, onStay: () -> Unit, title: String = "Leave without saving?") = ConfirmDialog(
    title, "What you typed will be lost.", "Discard changes",
    onConfirm = {
        onStay()
        onLeave()
    },
    onDismiss = onStay, danger = true, dismiss = "Keep editing",
)

/** "Forgot password?" for someone who is signed in, with their address filled in. */
@Composable
internal fun ForgotPasswordScreen(module: AuthModule, address: String) {
    val navigator = LocalNavigator.current
    val reset = viewModel { PasswordResetViewModel(module.core.api) }
    var email by rememberSaveable { mutableStateOf(address) }
    SubPage("Reset password") { ForgotPasswordPage(reset, email, { email = it }, "Done", navigator::back, it) }
}
