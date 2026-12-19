package com.productexit.app

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import com.productexit.app.ui.AppNavigation
import com.productexit.app.ui.theme.ProductExitTheme

class MainActivity : ComponentActivity() {
    private val container get() = (application as ProductExitApp).container

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)
        setContent {
            ProductExitTheme { AppNavigation(container) }
        }
    }

    override fun onStart() {
        super.onStart()
        // At launch, and again on coming back after being offline.
        container.session.restore()
    }
}
