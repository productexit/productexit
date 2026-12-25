package com.productexit.app.feature.account

import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import com.productexit.app.core.Core
import com.productexit.app.feature.common.Stub
import com.productexit.app.ui.AccountRoute
import com.productexit.app.ui.BuyerProfileRoute
import com.productexit.app.ui.EditProfileRoute
import com.productexit.app.ui.HelpRoute
import com.productexit.app.ui.IdentityRoute
import com.productexit.app.ui.LegalRoute
import com.productexit.app.ui.NotificationSettingsRoute
import com.productexit.app.ui.ProofOfFundsRoute

class AccountModule(val core: Core)

fun NavGraphBuilder.accountGraph(module: AccountModule) {
    composable<AccountRoute> { Stub("AccountRoute") }
    composable<EditProfileRoute> { Stub("EditProfileRoute") }
    composable<BuyerProfileRoute> { Stub("BuyerProfileRoute") }
    composable<ProofOfFundsRoute> { Stub("ProofOfFundsRoute") }
    composable<IdentityRoute> { Stub("IdentityRoute") }
    composable<NotificationSettingsRoute> { Stub("NotificationSettingsRoute") }
    composable<HelpRoute> { Stub("HelpRoute") }
    composable<LegalRoute> { Stub("LegalRoute") }
}
@kotlinx.serialization.Serializable data object ChangeEmailRoute
