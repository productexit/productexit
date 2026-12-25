package com.productexit.app.feature.account

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.HelpOutline
import androidx.compose.material.icons.automirrored.rounded.KeyboardArrowRight
import androidx.compose.material.icons.automirrored.rounded.MenuBook
import androidx.compose.material.icons.rounded.Badge
import androidx.compose.material.icons.rounded.Block
import androidx.compose.material.icons.rounded.BusinessCenter
import androidx.compose.material.icons.rounded.Calculate
import androidx.compose.material.icons.rounded.Delete
import androidx.compose.material.icons.rounded.Download
import androidx.compose.material.icons.rounded.Email
import androidx.compose.material.icons.rounded.ErrorOutline
import androidx.compose.material.icons.rounded.Key
import androidx.compose.material.icons.rounded.Newspaper
import androidx.compose.material.icons.rounded.Notifications
import androidx.compose.material.icons.rounded.Shield
import androidx.compose.material.icons.rounded.Verified
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.compose.viewModel
import com.productexit.app.BuildConfig
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.session.SessionState
import com.productexit.app.feature.auth.Muted
import com.productexit.app.feature.common.Avatar
import com.productexit.app.feature.common.Banner
import com.productexit.app.feature.common.ButtonKind
import com.productexit.app.feature.common.ConfirmDialog
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.Loading
import com.productexit.app.feature.common.NavRow
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.PeCard
import com.productexit.app.feature.common.SubPage
import com.productexit.app.feature.common.message
import com.productexit.app.model.User
import com.productexit.app.ui.BlockedPeopleRoute
import com.productexit.app.ui.BuyerProfileRoute
import com.productexit.app.ui.EditProfileRoute
import com.productexit.app.ui.GuidesRoute
import com.productexit.app.ui.HelpRoute
import com.productexit.app.ui.IdentityRoute
import com.productexit.app.ui.LocalNavigator
import com.productexit.app.ui.NewsletterRoute
import com.productexit.app.ui.NotificationSettingsRoute
import com.productexit.app.ui.SoldRoute
import com.productexit.app.ui.ValuationRoute
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.launch

/** How things stand, on the rows of the account. Null while it isn't known. */
class AccountHomeViewModel(private val account: AccountApi, private val settings: NotificationSettings) : ViewModel() {
    var twoFactor by mutableStateOf<String?>(null)
        private set
    var buyerProfile by mutableStateOf<String?>(null)
        private set
    var refreshing by mutableStateOf(false)
        private set
    private var isLoading = false

    /** @param pulled they asked for it. */
    fun load(pulled: Boolean = false) {
        if (isLoading) return
        isLoading = true
        refreshing = pulled
        viewModelScope.launch {
            coroutineScope {
                launch { account.refreshUser() }
                launch { settings.load() }
                launch { twoFactor = label { if (account.twoFactor().enabled) "On" else "Off" } }
                launch { buyerProfile = label { account.buyerProfile().label } }
            }
            isLoading = false
            refreshing = false
        }
    }

    private suspend fun label(read: suspend () -> String) = try {
        read()
    } catch (_: ApiException) {
        "Couldn't load"
    }
}

@Composable
internal fun AccountHomeScreen(module: AccountModule) {
    val state by module.core.session.state.collectAsStateWithLifecycle()
    SubPage("Account") { modifier ->
        when (val now = state) {
            is SessionState.SignedIn -> SignedInAccount(module, now.user, modifier)
            SessionState.Restoring -> Loading(modifier)
            SessionState.Offline, is SessionState.SignedOut -> SignedOutAccount(module, now, modifier)
        }
    }
}

@Composable
private fun SignedOutAccount(module: AccountModule, state: SessionState, modifier: Modifier) {
    val navigator = LocalNavigator.current
    val farewell by module.auth.farewell.collectAsStateWithLifecycle()
    FormColumn(modifier) {
        if (state == SessionState.Offline) {
            PeCard {
                Text("You're offline", style = MaterialTheme.typography.titleMedium)
                Muted("You're still signed in, but Product Exit can't be reached. Check your connection.", Modifier.padding(vertical = 8.dp))
                PeButton("Try again", module.core.session::restore)
            }
        } else {
            val said = farewell ?: (state as? SessionState.SignedOut)?.reason.message()
            if (said == null) {
                Muted("Sign in to make offers, message sellers and manage your account.")
            } else {
                Banner(said, Modifier.semantics { liveRegion = LiveRegionMode.Polite })
            }
        }
        PeButton("Sign in", navigator::signIn, kind = if (state == SessionState.Offline) ButtonKind.Outline else ButtonKind.Primary)
        PeButton("Create an account", navigator::signUp, kind = ButtonKind.Outline)
        More()
        Muted("Version ${BuildConfig.VERSION_NAME}")
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun SignedInAccount(module: AccountModule, user: User, modifier: Modifier) {
    val navigator = LocalNavigator.current
    val core = module.core
    val home = viewModel(key = "home-${user.id}") {
        AccountHomeViewModel(AccountApi(core.session, core.api, user.id), module.settings)
    }
    val settings by module.settings.state.collectAsStateWithLifecycle()
    var asksToSignOut by rememberSaveable { mutableStateOf(false) }
    LaunchedEffect(home) { home.load() }

    PullToRefreshBox(home.refreshing, { home.load(pulled = true) }, modifier) {
        FormColumn(Modifier.fillMaxSize()) {
            PeCard(onClick = { navigator.go(EditProfileRoute) }) {
                Row(horizontalArrangement = Arrangement.spacedBy(16.dp), verticalAlignment = Alignment.CenterVertically) {
                    Avatar(user.displayName, core.imageUrl(user.avatarUrl), 56.dp)
                    Column(Modifier.weight(1f)) {
                        Text(user.displayName, style = MaterialTheme.typography.titleMedium)
                        Muted("Name, photo, about you")
                    }
                    Icon(Icons.AutoMirrored.Rounded.KeyboardArrowRight, contentDescription = null)
                }
            }
            RowGroup {
                NavRow("Email", { navigator.go(ChangeEmailRoute) }, detail = user.email, icon = Icons.Rounded.Email)
                if (!user.emailVerified) {
                    NavRow("Confirm your email", module.auth.notices.confirmation::open, icon = Icons.Rounded.ErrorOutline, danger = true)
                }
                NavRow("Identity", { navigator.go(IdentityRoute) }, detail = user.kycStatus.label, icon = Icons.Rounded.Badge)
                NavRow("Buyer profile", { navigator.go(BuyerProfileRoute) }, detail = home.buyerProfile, icon = Icons.Rounded.BusinessCenter)
            }
            RowGroup("Security and privacy") {
                NavRow("Password", { navigator.go(ChangePasswordRoute) }, icon = Icons.Rounded.Key)
                NavRow("Two-factor", { navigator.go(TwoFactorRoute) }, detail = home.twoFactor, icon = Icons.Rounded.Shield)
                NavRow("Blocked people", { navigator.go(BlockedPeopleRoute) }, icon = Icons.Rounded.Block)
            }
            RowGroup("Preferences") {
                NavRow(
                    "Emails and currency", { navigator.go(NotificationSettingsRoute) }, detail = settings.summary,
                    icon = Icons.Rounded.Notifications,
                )
            }
            RowGroup("Your data") {
                NavRow("Download your data", { navigator.go(DataExportRoute) }, icon = Icons.Rounded.Download)
                NavRow("Delete account", { navigator.go(DeleteAccountRoute) }, icon = Icons.Rounded.Delete, danger = true)
            }
            More()
            PeButton("Sign out", { asksToSignOut = true }, kind = ButtonKind.Outline)
            Muted("Version ${BuildConfig.VERSION_NAME}")
        }
    }
    if (asksToSignOut) {
        ConfirmDialog(
            "Sign out?", "You'll be signed out of Product Exit on this device.", "Sign out",
            onConfirm = {
                asksToSignOut = false
                module.scope.launch { core.session.signOut() }
            },
            onDismiss = { asksToSignOut = false },
        )
    }
}

/** What needs no account. */
@Composable
private fun More() {
    val navigator = LocalNavigator.current
    RowGroup("More from Product Exit") {
        NavRow("Recently sold", { navigator.go(SoldRoute) }, icon = Icons.Rounded.Verified)
        NavRow("Guides", { navigator.go(GuidesRoute) }, icon = Icons.AutoMirrored.Rounded.MenuBook)
        NavRow("What is my SaaS worth?", { navigator.go(ValuationRoute) }, icon = Icons.Rounded.Calculate)
        NavRow("The weekly digest", { navigator.go(NewsletterRoute) }, icon = Icons.Rounded.Newspaper)
        NavRow("Help and legal", { navigator.go(HelpRoute) }, icon = Icons.AutoMirrored.Rounded.HelpOutline)
    }
}

/** Small, beside words that say what is happening. */
@Composable
internal fun Working(text: String) {
    Row(
        Modifier.semantics(mergeDescendants = true) { liveRegion = LiveRegionMode.Polite },
        horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically,
    ) {
        CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp)
        Text(text, style = MaterialTheme.typography.bodyMedium)
    }
}
