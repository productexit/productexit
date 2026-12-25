package com.productexit.app.feature.pages

import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.productexit.app.feature.common.BotCheckView
import com.productexit.app.feature.common.ErrorText
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.LocalCore
import com.productexit.app.feature.common.PeButton
import com.productexit.app.ui.LegalKind
import com.productexit.app.ui.LegalRoute
import com.productexit.app.ui.LocalNavigator

@Composable
fun NewsletterScreen(vm: NewsletterViewModel) {
    val state by vm.state.collectAsStateWithLifecycle()
    val navigator = LocalNavigator.current
    FormPage("Weekly digest", hasChanges = state.email.isNotEmpty()) { modifier ->
        FormColumn(modifier) {
            PageTitle(
                "The weekly digest",
                subtitle = "Every Monday: the best new software businesses for sale, what recently sold and at what multiple, and one guide.",
            )
            if (state.sent) {
                SuccessText(NewsletterViewModel.SENT)
            } else {
                EmailField("Email address", state.email, vm::edit, state.problem, vm::subscribe)
                BotCheckView(vm.botCheck, LocalCore.current.siteUrl, vm::retryBotCheck)
                ErrorText(state.notice)
                PeButton("Subscribe", vm::subscribe, busy = state.sending)
                Quiet("Unsubscribe from any email in one click.")
                LinkButton("Read the Privacy Policy", { navigator.go(LegalRoute(LegalKind.Privacy)) })
            }
        }
    }
}
