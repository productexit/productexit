package com.productexit.app.feature.inbox

import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import com.productexit.app.core.Core
import com.productexit.app.feature.common.Stub
import com.productexit.app.ui.InboxRoute
import com.productexit.app.ui.ThreadRoute
import com.productexit.app.feature.common.Blocks
import com.productexit.app.feature.common.Unread
import kotlinx.coroutines.flow.MutableStateFlow

class InboxModule(val core: Core, val blocks: Blocks) {
    val unread: Unread = object : Unread {
        override val count = MutableStateFlow(0)
        override fun refresh() = Unit
    }
}

fun NavGraphBuilder.inboxGraph(module: InboxModule) {
    composable<InboxRoute> { Stub("InboxRoute") }
    composable<ThreadRoute> { Stub("ThreadRoute") }
}
