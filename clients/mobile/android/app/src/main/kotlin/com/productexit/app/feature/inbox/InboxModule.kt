package com.productexit.app.feature.inbox

import android.app.Activity
import android.app.Application
import android.content.Context
import android.os.Bundle
import androidx.lifecycle.createSavedStateHandle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import androidx.navigation.toRoute
import com.productexit.app.core.Core
import com.productexit.app.core.net.Access
import com.productexit.app.feature.blocks.BlocksRepository
import com.productexit.app.feature.common.SignedInOnly
import com.productexit.app.feature.common.SubPage
import com.productexit.app.feature.common.TabScreen
import com.productexit.app.ui.InboxRoute
import com.productexit.app.ui.ThreadRoute
import com.productexit.app.core.session.SessionState
import com.productexit.app.feature.common.LocalCore
import androidx.compose.runtime.getValue
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.serialization.Serializable

private const val WHY = "Sign in to see your messages and activity."

class InboxModule(val core: Core, val blocks: BlocksRepository) {
    val messages = MessagesApi(core.api)
    val activity = ActivityApi(core.api)
    val unread = UnreadCounts(core.api, core.session, core.scope, inFront(core.context))

    /** Conversations read on their own screen, for the inbox behind it. */
    val readThreads = MutableSharedFlow<String>(extraBufferCapacity = 8)

    @Serializable
    private class Settings(val backgroundChecks: Boolean = false)

    suspend fun offersBackgroundChecks(): Boolean = core.api.get<Settings>("/api/v1/settings", access = Access.Public).backgroundChecks
}

fun NavGraphBuilder.inboxGraph(module: InboxModule) {
    val core = module.core
    composable<InboxRoute> { entry ->
        val route = entry.toRoute<InboxRoute>()
        TabScreen("Inbox") { modifier ->
            SignedInOnly(WHY, modifier) { user ->
                // One for each person who signs in while this is open.
                val vm = viewModel(key = user.id) {
                    InboxViewModel(user.id, module.messages, module.activity, module.unread, core.session, module.readThreads)
                }
                InboxScreen(vm, module.unread, route.activity, modifier)
            }
        }
    }
    composable<ThreadRoute> { entry ->
        val id = entry.toRoute<ThreadRoute>().conversationId
        val state by LocalCore.current.session.state.collectAsStateWithLifecycle()
        val user = (state as? SessionState.SignedIn)?.user
        if (user == null) {
            SubPage("Conversation") { modifier -> SignedInOnly(WHY, modifier) {} }
        } else {
            ThreadScreen(
                viewModel(key = user.id) {
                    ThreadViewModel(
                        user.id, id, module.messages, core.session, module.blocks, createSavedStateHandle(),
                        module::offersBackgroundChecks, core.files::save,
                        onRead = {
                            module.readThreads.tryEmit(it)
                            module.unread.refresh() // Reading it read its notification too.
                        },
                    )
                },
            )
        }
    }
}

/** Whether any screen of the app is visible. */
private fun inFront(context: Context): StateFlow<Boolean> {
    val inFront = MutableStateFlow(false)
    (context as Application).registerActivityLifecycleCallbacks(object : Application.ActivityLifecycleCallbacks {
        private var started = 0

        override fun onActivityStarted(activity: Activity) {
            started++
            inFront.value = true
        }

        override fun onActivityStopped(activity: Activity) {
            started--
            // While the phone turns, the next one is on its way.
            if (started == 0 && !activity.isChangingConfigurations) inFront.value = false
        }

        override fun onActivityCreated(activity: Activity, state: Bundle?) = Unit
        override fun onActivityResumed(activity: Activity) = Unit
        override fun onActivityPaused(activity: Activity) = Unit
        override fun onActivitySaveInstanceState(activity: Activity, state: Bundle) = Unit
        override fun onActivityDestroyed(activity: Activity) = Unit
    })
    return inFront
}
