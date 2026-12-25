package com.productexit.app.feature.common

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.widget.Toast
import androidx.browser.customtabs.CustomTabsIntent
import androidx.core.net.toUri

/** Opens pages outside the app. Give it an activity. */
class Browser(private val context: Context) {
    /** A browser tab over the app, for a page of this website or a service it uses, such as Stripe. */
    fun openTab(url: String) {
        val uri = url.toUri()
        if (uri.scheme != "https" && uri.scheme != "http") return
        start { CustomTabsIntent.Builder().setShowTitle(true).build().launchUrl(context, uri) }
    }

    /** Somebody else's page, or an email address: whichever app the person uses for it. */
    fun openOutside(url: String) {
        val uri = url.toUri()
        val action = when (uri.scheme?.lowercase()) {
            "https", "http" -> Intent.ACTION_VIEW
            "mailto" -> Intent.ACTION_SENDTO
            else -> return
        }
        start { context.startActivity(Intent(action, uri)) }
    }

    fun share(text: String) = start {
        context.startActivity(Intent.createChooser(Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, text), null))
    }

    private fun start(open: () -> Unit) = try {
        open()
    } catch (_: ActivityNotFoundException) {
        Toast.makeText(context, "No app on this phone can open that.", Toast.LENGTH_LONG).show()
    }

    companion object {
        /** Whether [url] is a secure page on one of [hosts], or on a subdomain of one. Check it before opening an address the server sent. */
        fun isOn(url: String, hosts: List<String>): Boolean {
            val uri = runCatching { java.net.URI(url) }.getOrNull() ?: return false
            val host = uri.host?.lowercase() ?: return false
            return uri.scheme.equals("https", ignoreCase = true) && uri.userInfo == null && uri.port in setOf(-1, 443) &&
                hosts.any { host == it || host.endsWith(".$it") }
        }
    }
}
