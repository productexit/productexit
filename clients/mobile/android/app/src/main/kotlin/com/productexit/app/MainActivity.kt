package com.productexit.app

import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import com.productexit.app.ui.AppLink
import com.productexit.app.ui.AppNavigation
import com.productexit.app.ui.theme.ProductExitTheme
import java.net.URI
import kotlinx.coroutines.flow.MutableStateFlow

class MainActivity : ComponentActivity() {
    private val container get() = (application as ProductExitApp).container
    private val links = MutableStateFlow<AppLink?>(null)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        // Not after a rotation: that link has been opened.
        if (savedInstanceState == null) take(intent)
        setContent { ProductExitTheme { AppNavigation(container, links) } }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        take(intent)
    }

    override fun onStart() {
        super.onStart()
        // Picks up a sign-in that couldn't be checked while offline. Otherwise does nothing.
        container.core.session.restore()
    }

    private fun take(intent: Intent) {
        if (intent.action != Intent.ACTION_VIEW) return
        // Reopening from Recents sends the old intent again.
        if (intent.flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY != 0) return
        links.value = intent.dataString?.let { AppLink.fromWeb(it, host = URI(container.core.siteUrl).host) }
    }
}
