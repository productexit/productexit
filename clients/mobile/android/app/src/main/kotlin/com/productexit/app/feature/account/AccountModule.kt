package com.productexit.app.feature.account

import androidx.compose.runtime.Composable
import androidx.lifecycle.compose.LifecycleStartEffect
import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import androidx.navigation.toRoute
import com.productexit.app.core.Core
import com.productexit.app.feature.auth.AuthModule
import com.productexit.app.ui.AccountRoute
import com.productexit.app.ui.BuyerProfileRoute
import com.productexit.app.ui.EditProfileRoute
import com.productexit.app.ui.HelpRoute
import com.productexit.app.ui.IdentityRoute
import com.productexit.app.ui.LegalRoute
import com.productexit.app.ui.LocalNavigator
import com.productexit.app.ui.NotificationSettingsRoute
import com.productexit.app.ui.ProofOfFundsRoute
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.plus
import kotlinx.serialization.Serializable

@Serializable data object ChangeEmailRoute
@Serializable data object ChangePasswordRoute
@Serializable data object TwoFactorRoute
@Serializable data object TwoFactorSetupRoute
@Serializable data class TwoFactorChangeRoute(val change: TwoFactorChange)
@Serializable data object DataExportRoute
@Serializable data object DeleteAccountRoute

class AccountModule(val core: Core, internal val auth: AuthModule) {
    /** For what outlives a screen. On the main thread. */
    internal val scope: CoroutineScope = core.scope + Dispatchers.Main.immediate
    val settings = NotificationSettings(core.session, core.api) { core.settings.get().supportedCurrencies }

    init {
        // Each in its own coroutine: a slow answer about one person mustn't hold back the news that they signed out.
        scope.launch { core.session.state.collect { scope.launch { settings.sessionChanged() } } }
        // The whole app shows prices in it, whichever screen is open.
        scope.launch { settings.state.collect { core.currency.set(it.displayCurrency) } }
    }
}

/** Reads the settings again when the app comes to the front: they may have changed on the website. */
@Composable
fun KeepSettingsCurrent(module: AccountModule) = LifecycleStartEffect(module) {
    module.scope.launch { module.settings.load() }
    onStopOrDispose {}
}

fun NavGraphBuilder.accountGraph(module: AccountModule) {
    composable<AccountRoute> { AccountHomeScreen(module) }
    composable<EditProfileRoute> { EditProfileScreen() }
    composable<ChangeEmailRoute> { ChangeEmailScreen(module) }
    composable<ChangePasswordRoute> { ChangePasswordScreen() }
    composable<TwoFactorRoute> { TwoFactorScreen(module) }
    composable<TwoFactorSetupRoute> { TwoFactorSetupScreen() }
    composable<TwoFactorChangeRoute> { TwoFactorChangeScreen(it.toRoute<TwoFactorChangeRoute>().change) }
    composable<BuyerProfileRoute> { BuyerProfileScreen() }
    composable<ProofOfFundsRoute> { ProofOfFundsScreen() }
    composable<IdentityRoute> { IdentityScreen() }
    composable<NotificationSettingsRoute> { NotificationSettingsScreen(module) }
    composable<DataExportRoute> { DataExportScreen() }
    composable<DeleteAccountRoute> { DeleteAccountScreen(module) }
    composable<HelpRoute> { HelpScreen() }
    composable<LegalRoute> { LegalPage(it.toRoute<LegalRoute>().kind, null, LocalNavigator.current::back) }
    composable<LegalVersionRoute> {
        val route = it.toRoute<LegalVersionRoute>()
        LegalPage(route.kind, route.version, LocalNavigator.current::back)
    }
}
