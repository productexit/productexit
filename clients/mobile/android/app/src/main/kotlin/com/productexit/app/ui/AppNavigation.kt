package com.productexit.app.ui

import androidx.annotation.DrawableRes
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation.NavBackStackEntry
import androidx.navigation.NavDestination.Companion.hasRoute
import androidx.navigation.NavDestination.Companion.hierarchy
import androidx.navigation.NavGraph.Companion.findStartDestination
import androidx.navigation.NavHostController
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import androidx.navigation.toRoute
import com.productexit.app.AppContainer
import com.productexit.app.R
import com.productexit.app.core.session.SessionState
import com.productexit.app.feature.account.AccountScreen
import com.productexit.app.feature.browse.BrowseScreen
import com.productexit.app.feature.browse.BrowseViewModel
import com.productexit.app.feature.common.Message
import com.productexit.app.feature.common.PlaceholderTab
import com.productexit.app.feature.common.TitledScreen
import com.productexit.app.feature.signin.SignInScreen
import com.productexit.app.feature.signin.SignInViewModel
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

// Routes. A screen's arguments are its properties.
@Serializable private object Browse
@Serializable private object Watchlist
@Serializable private object Messages
@Serializable private object Studio
@Serializable private object Account
@Serializable private object SignIn
@Serializable private data class Listing(val id: String, val name: String)

private enum class Tab(val label: String, @param:DrawableRes val icon: Int, val route: Any) {
    BrowseTab("Browse", R.drawable.ic_search, Browse),
    WatchlistTab("Watchlist", R.drawable.ic_heart, Watchlist),
    MessagesTab("Messages", R.drawable.ic_mail, Messages),
    StudioTab("Studio", R.drawable.ic_studio, Studio),
    AccountTab("Account", R.drawable.ic_person, Account),
}

@Composable
fun AppNavigation(container: AppContainer) {
    val nav = rememberNavController()
    val entry by nav.currentBackStackEntryAsState()
    val session by container.session.state.collectAsStateWithLifecycle()
    val scope = rememberCoroutineScope()
    val signIn = { nav.navigate(SignIn) { launchSingleTop = true } }
    val retry = container.session::restore

    Scaffold(
        // Each screen's own title bar deals with the top inset.
        contentWindowInsets = WindowInsets(0),
        bottomBar = { if (entry.currentTab() != null) TabBar(nav, entry.currentTab()) },
    ) { padding ->
        NavHost(nav, startDestination = Browse, Modifier.padding(padding).consumeWindowInsets(padding)) {
            composable<Browse> {
                val viewModel = viewModel {
                    BrowseViewModel(
                        container.listings,
                        container.session.state.map { (it as? SessionState.SignedIn)?.user?.id },
                    )
                }
                BrowseScreen(viewModel, onOpen = { nav.navigate(Listing(it.id, it.name)) { launchSingleTop = true } })
            }
            composable<Watchlist> { PlaceholderTab("Watchlist", "Keep an eye on listings you like.", session, signIn, retry) }
            composable<Messages> { PlaceholderTab("Messages", "Talk to buyers and sellers.", session, signIn, retry) }
            composable<Studio> { PlaceholderTab("Studio", "List and manage what you're selling.", session, signIn, retry) }
            composable<Account> {
                AccountScreen(session, signIn, retry, onSignOut = { scope.launch { container.session.signOut() } })
            }
            composable<Listing> { ListingPlaceholder(it.toRoute<Listing>().name, onBack = { nav.popBackStack() }) }
            composable<SignIn> { signInEntry ->
                SignInScreen(
                    viewModel { SignInViewModel(container.session) },
                    onClose = {
                        // Only if it's still on top: a second tap must not close what's underneath.
                        if (nav.currentBackStackEntry?.id == signInEntry.id) nav.popBackStack()
                    },
                )
            }
        }
    }
}

@Composable
private fun TabBar(nav: NavHostController, current: Tab?) {
    NavigationBar {
        Tab.entries.forEach { tab ->
            NavigationBarItem(
                selected = tab == current,
                onClick = {
                    nav.navigate(tab.route) {
                        // One copy of each tab, which keeps its place when the person comes back.
                        popUpTo(nav.graph.findStartDestination().id) { saveState = true }
                        launchSingleTop = true
                        restoreState = true
                    }
                },
                icon = { Icon(painterResource(tab.icon), contentDescription = null) },
                label = { Text(tab.label, maxLines = 1) },
            )
        }
    }
}

@Composable
private fun ListingPlaceholder(name: String, onBack: () -> Unit) {
    TitledScreen(name, { IconButton(onBack) { Icon(painterResource(R.drawable.ic_back), "Back") } }) { modifier ->
        Message(
            "Not built yet",
            "Listing pages aren't in the app yet. Use the Product Exit website for now.",
            modifier.fillMaxSize().verticalScroll(rememberScrollState()),
        )
    }
}

private fun NavBackStackEntry?.currentTab(): Tab? = this?.destination?.hierarchy?.firstNotNullOfOrNull { destination ->
    Tab.entries.firstOrNull { destination.hasRoute(it.route::class) }
}
