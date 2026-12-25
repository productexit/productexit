package com.productexit.app.ui

import androidx.compose.runtime.staticCompositionLocalOf
import androidx.navigation.NavController
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.core.session.SessionState
import com.productexit.app.feature.common.Browser
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/** How screens go somewhere else. Get it with [LocalNavigator]. */
class Navigator(
    private val nav: NavController,
    private val session: SessionRepository,
    private val browser: Browser,
    private val siteUrl: String,
    /** Confirms an email address, signing in first if need be. */
    private val onVerifyEmail: (String) -> Unit,
) {
    val host: String = java.net.URI(siteUrl).host

    private var pending: (() -> Unit)? = null

    private val _websitePage = MutableStateFlow<String?>(null)

    /** A page of the website the app doesn't have, for the notice over the screen. */
    val websitePage: StateFlow<String?> = _websitePage.asStateFlow()

    /** Opens one of the routes in Routes.kt, or a feature's own. A double tap opens it once. */
    fun go(route: Any) = nav.navigate(route) { launchSingleTop = true }

    fun back() {
        // Never pops the first screen, or a double tap would leave an empty window.
        if (nav.previousBackStackEntry != null) nav.popBackStack()
    }

    /**
     * Runs [action] at once when signed in. Otherwise asks the person to sign in first, and runs it
     * after that, or never if they turn back.
     */
    fun requireSignIn(action: () -> Unit) {
        if (session.state.value is SessionState.SignedIn) return action()
        pending = action
        go(SignInRoute)
    }

    fun signIn() {
        pending = null
        go(SignInRoute)
    }

    fun signUp() {
        pending = null
        go(SignUpRoute)
    }

    /** Called by the sign-in screens when they leave the stack. */
    fun signInClosed(signedIn: Boolean) {
        val action = pending
        pending = null
        if (signedIn) action?.invoke()
    }

    fun open(link: AppLink) {
        when (link) {
            AppLink.Home -> tab(BrowseRoute)
            AppLink.Inbox -> tab(InboxRoute())
            AppLink.Offers -> tab(OffersRoute)
            is AppLink.Saved -> tab(SavedRoute(link.part))
            is AppLink.Listing -> go(ListingRoute(link.ref.ref, link.ref.share, link.ref.src))
            is AppLink.Thread -> go(ThreadRoute(link.id))
            AppLink.BuyerProfile -> go(BuyerProfileRoute)
            is AppLink.Account -> go(
                when (link.page) {
                    AccountPage.Home -> AccountRoute
                    AccountPage.Profile -> EditProfileRoute
                    AccountPage.Notifications -> NotificationSettingsRoute
                    AccountPage.Help -> HelpRoute
                },
            )
            is AppLink.Legal -> go(LegalRoute(link.kind))
            is AppLink.Profile -> go(ProfileRoute(link.userId))
            AppLink.Sold -> go(SoldRoute)
            is AppLink.Sale -> go(SaleRoute(link.id))
            is AppLink.Story -> go(StoryRoute(link.id))
            AppLink.Guides -> go(GuidesRoute)
            is AppLink.Guide -> go(GuideRoute(link.slug))
            AppLink.Valuation -> go(ValuationRoute)
            AppLink.Newsletter -> go(NewsletterRoute)
            is AppLink.VerifyEmail -> onVerifyEmail(link.token)
            is AppLink.Website -> _websitePage.value = link.path
        }
    }

    /** A notification's `link`, or any path on the website. */
    fun openPath(path: String) = open(AppLink.parse(path))

    /** A link in text: a page the app has, a notice, or the browser. One that must not be followed does nothing. */
    fun openUrl(url: String) {
        when (val target = LinkTarget.parse(url, host)) {
            is LinkTarget.InApp -> open(target.link)
            is LinkTarget.External -> browser.openOutside(target.url)
            null -> Unit
        }
    }

    /** Opens a page of the website in a browser tab over the app. */
    fun openWebsite(path: String) = browser.openTab(siteUrl.trimEnd('/') + path)

    fun closeWebsiteNotice() {
        _websitePage.value = null
    }

    /** A tab, at its first screen. */
    fun tab(route: Any) = nav.navigate(route) {
        popUpTo(BrowseRoute) { inclusive = route == BrowseRoute }
        launchSingleTop = true
    }
}

val LocalNavigator = staticCompositionLocalOf<Navigator> { error("No Navigator") }
