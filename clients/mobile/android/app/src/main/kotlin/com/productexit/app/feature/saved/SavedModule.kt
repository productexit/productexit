package com.productexit.app.feature.saved

import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import com.productexit.app.core.Core
import com.productexit.app.feature.common.Stub
import com.productexit.app.ui.SavedRoute
import com.productexit.app.feature.common.Watches
import kotlinx.coroutines.flow.MutableStateFlow

class SavedModule(val core: Core) {
    val watches: Watches = object : Watches {
        override val ids = MutableStateFlow(emptySet<String>())
        override suspend fun set(listingId: String, watching: Boolean) = Unit
    }
}

fun NavGraphBuilder.savedGraph(module: SavedModule) {
    composable<SavedRoute> { Stub("SavedRoute") }
}
