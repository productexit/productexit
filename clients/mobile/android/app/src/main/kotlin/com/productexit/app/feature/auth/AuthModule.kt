package com.productexit.app.feature.auth

import androidx.compose.runtime.Composable
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import com.productexit.app.core.Core
import com.productexit.app.feature.common.Stub
import com.productexit.app.ui.ForgotPasswordRoute
import com.productexit.app.ui.LocalNavigator
import com.productexit.app.ui.SignInRoute
import com.productexit.app.ui.SignUpRoute

class AuthModule(val core: Core) {
    /** Confirms the address with the token of an emailed link, signing in first if need be. */
    fun confirmEmail(token: String) = Unit
}

/** Over every screen: confirm your email, agree to updated terms. */
@Composable
fun AuthNotices(module: AuthModule) = Unit

fun NavGraphBuilder.authGraph(module: AuthModule) {
    composable<SignInRoute> {
        val navigator = LocalNavigator.current
        SignInScreen(viewModel { SignInViewModel(module.core.session) }, onClose = navigator::back)
    }
    composable<SignUpRoute> { Stub("SignUpRoute") }
    composable<ForgotPasswordRoute> { Stub("ForgotPasswordRoute") }
}
