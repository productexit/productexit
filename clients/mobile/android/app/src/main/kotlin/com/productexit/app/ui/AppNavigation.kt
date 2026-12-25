package com.productexit.app.ui

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.FavoriteBorder
import androidx.compose.material.icons.rounded.Inbox
import androidx.compose.material.icons.rounded.LocalOffer
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Badge
import androidx.compose.material3.BadgedBox
import androidx.compose.material3.Icon
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.Density
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.navigation.NavBackStackEntry
import androidx.navigation.NavDestination.Companion.hasRoute
import androidx.navigation.NavDestination.Companion.hierarchy
import androidx.navigation.NavHostController
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import com.productexit.app.AppContainer
import com.productexit.app.feature.account.KeepSettingsCurrent
import com.productexit.app.feature.account.accountGraph
import com.productexit.app.feature.auth.AuthNotices
import com.productexit.app.feature.auth.ConfirmEmailBanner
import com.productexit.app.feature.auth.authGraph
import com.productexit.app.feature.blocks.blocksGraph
import com.productexit.app.feature.browse.browseGraph
import com.productexit.app.feature.common.Browser
import com.productexit.app.feature.common.LocalCore
import com.productexit.app.feature.common.StepUpHost
import com.productexit.app.feature.inbox.inboxGraph
import com.productexit.app.feature.listing.listingGraph
import com.productexit.app.feature.offers.offersGraph
import com.productexit.app.feature.pages.pagesGraph
import com.productexit.app.feature.saved.savedGraph
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.filterNotNull

private enum class Tab(val label: String, val icon: ImageVector, val route: Any) {
    Browse("Browse", Icons.Rounded.Search, BrowseRoute),
    Saved("Saved", Icons.Rounded.FavoriteBorder, SavedRoute()),
    Inbox("Inbox", Icons.Rounded.Inbox, InboxRoute()),
    Offers("Offers", Icons.Rounded.LocalOffer, OffersRoute),
}

/** @param links web links Android gave the app. Each is taken once. */
@Composable
fun AppNavigation(container: AppContainer, links: MutableStateFlow<AppLink?>) {
    val core = container.core
    val nav = rememberNavController()
    val context = LocalContext.current
    val navigator = remember(nav, context) {
        Navigator(nav, core.session, Browser(context), core.siteUrl, onVerifyEmail = { container.auth.confirmEmail(it) })
    }
    val entry by nav.currentBackStackEntryAsState()
    val unread by container.inbox.unread.count.collectAsStateWithLifecycle()

    LaunchedEffect(navigator) {
        links.filterNotNull().collect {
            links.value = null
            navigator.open(it)
        }
    }

    CompositionLocalProvider(LocalNavigator provides navigator, LocalCore provides core) {
        Scaffold(
            // Each screen's own title bar deals with the top inset.
            contentWindowInsets = WindowInsets(0),
            bottomBar = { entry.currentTab()?.let { TabBar(nav, it, unread) } },
        ) { padding ->
            Column(Modifier.padding(padding).consumeWindowInsets(padding)) {
                NavHost(nav, startDestination = BrowseRoute, Modifier.weight(1f)) {
                    browseGraph(container.browse)
                    savedGraph(container.saved)
                    inboxGraph(container.inbox)
                    offersGraph(container.offers)
                    listingGraph(container.listing)
                    pagesGraph(container.pages)
                    blocksGraph(container.blocks)
                    accountGraph(container.account)
                    authGraph(container.auth)
                }
                if (entry.currentTab() != null) ConfirmEmailBanner(container.auth)
            }
        }
        AuthNotices(container.auth)
        KeepSettingsCurrent(container.account)
        WebsiteNotice(navigator)
        StepUpHost(core.api)
    }
}

@Composable
private fun TabBar(nav: NavHostController, current: Tab, unread: Int) {
    NavigationBar {
        Tab.entries.forEach { tab ->
            val badge = if (tab == Tab.Inbox) unread else 0
            NavigationBarItem(
                selected = tab == current,
                onClick = {
                    nav.navigate(tab.route) {
                        // One copy of each tab, which keeps its place when the person comes back.
                        popUpTo(BrowseRoute) { saveState = true }
                        launchSingleTop = true
                        restoreState = true
                    }
                },
                icon = {
                    BadgedBox({ if (badge > 0) Badge { Text(if (badge > 99) "99+" else "$badge") } }) {
                        Icon(tab.icon, contentDescription = null)
                    }
                },
                label = { TabLabel(tab.label) },
                modifier = if (badge > 0) Modifier.semantics { contentDescription = "${tab.label}, $badge unread" } else Modifier,
            )
        }
    }
}

/** Four labels side by side don't fit a small phone at the largest text sizes, so they stop growing at 130%. */
@Composable
private fun TabLabel(text: String) {
    val density = LocalDensity.current
    CompositionLocalProvider(LocalDensity provides Density(density.density, density.fontScale.coerceAtMost(1.3f))) {
        Text(text, maxLines = 1)
    }
}

/** A page of the website the app doesn't have. */
@Composable
private fun WebsiteNotice(navigator: Navigator) {
    val path by navigator.websitePage.collectAsStateWithLifecycle()
    val page = path ?: return
    val isPurchase = PurchasePages.contains(page)
    AlertDialog(
        onDismissRequest = navigator::closeWebsiteNotice,
        title = { Text(if (isPurchase) "Not in the app" else "On the website") },
        text = { Text(if (isPurchase) PurchasePages.NOTICE else websiteText(page)) },
        confirmButton = {
            if (isPurchase) {
                TextButton(navigator::closeWebsiteNotice) { Text("OK") }
            } else {
                TextButton({
                    navigator.closeWebsiteNotice()
                    navigator.openWebsite(page)
                }) { Text("Open the website") }
            }
        },
        dismissButton = { if (!isPurchase) TextButton(navigator::closeWebsiteNotice) { Text("Close") } },
    )
}

internal fun websiteText(path: String): String = when (path.split('/').getOrNull(1)?.substringBefore('?')) {
    "deals" -> "Deal rooms are on the Product Exit website: signing, escrow and the handover."
    "studio" -> "Selling is on the Product Exit website: your listings, offers and buyers."
    else -> "This page is on the Product Exit website."
}

private fun NavBackStackEntry?.currentTab(): Tab? = this?.destination?.hierarchy?.firstNotNullOfOrNull { destination ->
    Tab.entries.firstOrNull { destination.hasRoute(it.route::class) }
}
