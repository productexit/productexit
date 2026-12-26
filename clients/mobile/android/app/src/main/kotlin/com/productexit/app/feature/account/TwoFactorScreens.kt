package com.productexit.app.feature.account

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.graphics.BitmapFactory
import android.view.Window
import android.view.WindowManager
import androidx.activity.compose.BackHandler
import androidx.activity.compose.LocalActivity
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.autofill.ContentType
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.FilterQuality
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.core.net.toUri
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.compose.viewModel
import com.productexit.app.core.net.ApiException
import com.productexit.app.feature.auth.CodeField
import com.productexit.app.feature.auth.FormField
import com.productexit.app.feature.auth.GoToProblem
import com.productexit.app.feature.auth.Intro
import com.productexit.app.feature.auth.LinkButton
import com.productexit.app.feature.auth.Muted
import com.productexit.app.feature.auth.Notice
import com.productexit.app.feature.auth.PasswordField
import com.productexit.app.feature.auth.rememberAnchors
import com.productexit.app.feature.common.Browser
import com.productexit.app.feature.common.ButtonKind
import com.productexit.app.feature.common.ConfirmDialog
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.LoadableContent
import com.productexit.app.feature.common.NavRow
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.PeCard
import com.productexit.app.feature.common.SectionTitle
import com.productexit.app.feature.common.SubPage
import com.productexit.app.feature.common.TitledScreen
import com.productexit.app.feature.common.userMessage
import com.productexit.app.ui.LocalNavigator
import kotlinx.coroutines.launch

class TwoFactorViewModel(private val account: AccountApi) : ViewModel() {
    var state by mutableStateOf<Loadable<TwoFactorStatus>>(Loadable.Loading)
        private set
    private var isLoading = false

    fun load() {
        if (isLoading) return
        isLoading = true
        state = (state as? Loadable.Loaded)?.copy(refreshing = true) ?: Loadable.Loading
        viewModelScope.launch {
            state = try {
                Loadable.Loaded(account.twoFactor())
            } catch (e: ApiException) {
                (state as? Loadable.Loaded)?.copy(refreshing = false, refreshError = e.userMessage()) ?: Loadable.Failed(e.userMessage())
            }
            isLoading = false
        }
    }
}

/** Whether two-factor is on, and what can be done about it. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun TwoFactorScreen(module: AccountModule) = Personal("Two-factor", "Sign in to manage two-factor.") { user, account ->
    val navigator = LocalNavigator.current
    val viewModel = viewModel(key = "two-factor-${user.id}") { TwoFactorViewModel(account) }
    // Also on coming back from turning it on or off.
    LaunchedEffect(viewModel) { viewModel.load() }
    SubPage("Two-factor") { modifier ->
        val state = viewModel.state
        LoadableContent(state, viewModel::load, modifier) { status ->
            val loaded = state as? Loadable.Loaded
            PullToRefreshBox(loaded?.refreshing == true, viewModel::load, modifier) {
                FormColumn(Modifier.fillMaxSize()) {
                    loaded?.refreshError?.let { Notice("This may be out of date. $it") }
                    if (status.enabled) {
                        PeCard {
                            Text("Two-factor is on", style = MaterialTheme.typography.titleMedium)
                            status.enabledAt?.let { Muted("Since ${formatDay(it)}", Modifier.padding(top = 8.dp)) }
                            Muted("Recovery codes left: ${status.recoveryCodesLeft}", Modifier.padding(top = 8.dp))
                        }
                        Muted("A recovery code signs you in once if you lose your authenticator app.")
                        RowGroup {
                            NavRow("Replace recovery codes", { navigator.go(TwoFactorChangeRoute(TwoFactorChange.ReplaceCodes)) })
                            NavRow("Turn off two-factor", { navigator.go(TwoFactorChangeRoute(TwoFactorChange.TurnOff)) }, danger = true)
                        }
                    } else {
                        PeCard {
                            Text("Two-factor is off", style = MaterialTheme.typography.titleMedium)
                            Muted(
                                "With it on, signing in also takes a code from an authenticator app, so a stolen password isn't enough.",
                                Modifier.padding(top = 8.dp),
                            )
                        }
                        if (user.emailVerified) {
                            PeButton("Turn on two-factor", { navigator.go(TwoFactorSetupRoute) })
                        } else {
                            Muted("Confirm your email first, then you can turn on two-factor.")
                            PeButton("Confirm your email", module.auth.notices.confirmation::open)
                        }
                    }
                }
            }
        }
    }
}

/** Turns two-factor on. The phone can't scan its own screen, so opening the authenticator app comes before the QR code. */
@Composable
internal fun TwoFactorSetupScreen() = Personal("Turn on two-factor", "Sign in to turn on two-factor.") { user, account ->
    val navigator = LocalNavigator.current
    val setup = viewModel(key = "two-factor-setup-${user.id}") { TwoFactorSetupViewModel(account) }
    val state = setup.state
    SecureScreen()
    when (val step = state.step) {
        is TwoFactorStep.Codes -> RecoveryCodesPage(step.codes, navigator::back)
        // Or the recovery codes would come to nobody.
        else -> GuardedPage("Turn on two-factor", busy = state.busy && step is TwoFactorStep.Key) { modifier ->
            when (step) {
                TwoFactorStep.Start -> FormColumn(modifier) {
                    Intro("Turn on two-factor", "Enter your password first.")
                    PasswordField("Password", state.password, setup::setPassword, onDone = setup::start)
                    Notice(state.notice)
                    PeButton("Continue", setup::start, busy = state.busy)
                }
                is TwoFactorStep.Key -> FormColumn(modifier) { KeyStep(setup, state, step.key) }
                TwoFactorStep.CodesLost -> FormColumn(modifier) {
                    Intro("Two-factor is on")
                    Notice(
                        "Your recovery codes didn't reach this phone. " +
                            "Make new ones now, or you could be locked out if you lose your authenticator app.",
                    )
                    PeButton("Make recovery codes", {
                        navigator.back()
                        navigator.go(TwoFactorChangeRoute(TwoFactorChange.ReplaceCodes))
                    })
                }
                is TwoFactorStep.Codes -> Unit
            }
        }
    }
}

@Composable
private fun KeyStep(setup: TwoFactorSetupViewModel, state: TwoFactorSetupState, key: TwoFactorKey) {
    val context = LocalContext.current
    var notice by remember { mutableStateOf<String?>(null) }
    var copied by remember { mutableStateOf(false) }
    var showsQr by remember { mutableStateOf(false) }
    val anchors = rememberAnchors(listOf(Unit))
    GoToProblem(state.attempt, Unit, anchors)

    PeCard {
        SectionTitle("1. Add Product Exit to your authenticator app", Modifier.padding(bottom = 12.dp))
        key.link?.let { link ->
            PeButton("Open in authenticator", {
                notice = if (context.openAuthenticator(link)) null
                else "No authenticator app opened. Copy the key instead, and paste it into your app."
            })
        }
        Notice(notice)
        Muted("Or enter this key in the app:", Modifier.padding(top = 12.dp))
        Text(
            key.spacedSecret,
            Modifier.padding(vertical = 8.dp).semantics { contentDescription = "Key: ${key.secret.toList().joinToString(" ")}" },
            fontFamily = FontFamily.Monospace, style = MaterialTheme.typography.titleMedium,
        )
        PeButton(if (copied) "Copied" else "Copy key", {
            context.copyText(key.secret, secret = true)
            copied = true
        }, kind = ButtonKind.Outline)
        val picture = remember(key) { key.qrCode?.let { BitmapFactory.decodeByteArray(it, 0, it.size) }?.asImageBitmap() }
        if (picture != null) {
            LinkButton(if (showsQr) "Hide the QR code" else "Use another device", { showsQr = !showsQr })
            if (showsQr) {
                Muted("Scan this with the authenticator app on the other device.", Modifier.padding(bottom = 12.dp))
                // White around it, or a camera can't read it on a dark page.
                Image(
                    picture, "QR code for your authenticator app",
                    Modifier.widthIn(max = 220.dp).fillMaxWidth().background(Color.White).padding(8.dp),
                    contentScale = ContentScale.FillWidth, filterQuality = FilterQuality.None,
                )
            }
        }
    }
    PeCard {
        SectionTitle("2. Enter the code it shows", Modifier.padding(bottom = 12.dp))
        FormField(
            "6-digit code", state.code, setup::setCode, problem = state.problem, anchor = anchors[Unit], autofill = ContentType.SmsOtpCode,
            keyboard = KeyboardOptions(keyboardType = KeyboardType.Number, imeAction = ImeAction.Done), onDone = setup::confirm,
        )
        Notice(state.notice)
        PeButton("Turn on two-factor", setup::confirm, Modifier.padding(vertical = 12.dp), busy = state.busy)
        Muted("Next you get recovery codes to keep somewhere safe.")
    }
}

/** Shows recovery codes, once. There is no Back: the way out asks whether they are kept. */
@Composable
private fun RecoveryCodesPage(codes: RecoveryCodes, onDone: () -> Unit) {
    val context = LocalContext.current
    var kept by remember { mutableStateOf(false) }
    var copied by remember { mutableStateOf(false) }
    var asks by remember { mutableStateOf(false) }
    BackHandler { asks = true }
    TitledScreen("Recovery codes") { modifier ->
        FormColumn(modifier) {
            Intro(
                "Save your recovery codes",
                "Each one signs you in once if you lose your authenticator app. We can't show them again.",
            )
            PeCard {
                codes.recoveryCodes.forEach { code ->
                    Text(
                        code, Modifier.padding(vertical = 4.dp).semantics { contentDescription = code.toList().joinToString(" ") },
                        fontFamily = FontFamily.Monospace, style = MaterialTheme.typography.titleMedium,
                    )
                }
            }
            PeButton("Save or share", {
                Browser(context).share(codes.text)
                kept = true
            })
            PeButton(if (copied) "Copied" else "Copy", {
                context.copyText(codes.text, secret = true)
                copied = true
                kept = true
            }, kind = ButtonKind.Outline)
            Muted("Keep them in your password manager or on paper, and not only on this phone.")
            PeButton("I've saved them", { asks = true })
        }
    }
    if (asks) {
        ConfirmDialog(
            if (kept) "Are the codes somewhere safe?" else "You haven't copied or shared the codes",
            "You won't see them again. Without them, losing your authenticator app can lock you out.",
            if (kept) "Yes, I'm done" else "I wrote them down",
            onConfirm = {
                asks = false
                onDone()
            },
            onDismiss = { asks = false }, dismiss = "Not yet",
        )
    }
}

/** Replacing the recovery codes or turning two-factor off: both need a fresh code. */
@Composable
internal fun TwoFactorChangeScreen(change: TwoFactorChange) = Personal("Two-factor", "Sign in to manage two-factor.") { user, account ->
    val navigator = LocalNavigator.current
    val viewModel = viewModel(key = "two-factor-$change-${user.id}") { TwoFactorChangeViewModel(change, account) }
    val state = viewModel.state
    val codes = state.codes
    SecureScreen()
    if (codes != null) return@Personal RecoveryCodesPage(codes, navigator::back)
    LaunchedEffect(state.done) { if (state.done) navigator.back() }

    val title = if (change == TwoFactorChange.TurnOff) "Turn off two-factor" else "Replace recovery codes"
    GuardedPage(title, busy = state.busy) { modifier ->
        FormColumn(modifier) {
            Intro(
                title,
                if (change == TwoFactorChange.TurnOff) "Signing in will need only your password again."
                else "You get new ones, and the ones you have stop working.",
            )
            Muted(
                if (viewModel.recovery) "Enter one of the recovery codes you saved."
                else "Enter the 6-digit code from your authenticator app.",
            )
            CodeField(viewModel.recovery, viewModel.code, { viewModel.code = it }, onDone = viewModel::submit)
            Notice(state.notice)
            PeButton(
                if (change == TwoFactorChange.TurnOff) "Turn off two-factor" else "Make new codes", viewModel::submit, busy = state.busy,
            )
            LinkButton(
                if (viewModel.recovery) "Use an authenticator code" else "Use a recovery code", viewModel::switchKind, enabled = !state.busy,
            )
        }
    }
}

/** Keeps the page out of screenshots, recordings and the list of recent apps. */
@Composable
private fun SecureScreen() {
    val window = LocalActivity.current?.window ?: return
    DisposableEffect(window) {
        secured[window] = (secured[window] ?: 0) + 1
        window.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        onDispose {
            val left = (secured[window] ?: 1) - 1
            if (left > 0) {
                secured[window] = left
            } else {
                secured.remove(window)
                window.clearFlags(WindowManager.LayoutParams.FLAG_SECURE)
            }
        }
    }
}

/** How many secret pages each window shows. One can open before the page it replaces has gone. */
private val secured = mutableMapOf<Window, Int>()

private fun Context.openAuthenticator(link: String): Boolean = try {
    startActivity(Intent(Intent.ACTION_VIEW, link.toUri()))
    true
} catch (_: ActivityNotFoundException) {
    false
}
