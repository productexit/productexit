package com.productexit.app.feature.account

import android.content.ActivityNotFoundException
import android.content.ClipData
import android.content.ClipDescription
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.PersistableBundle
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ContentCopy
import androidx.compose.material.icons.rounded.Email
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.core.net.toUri
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.compose.viewModel
import com.productexit.app.core.net.ApiException
import com.productexit.app.feature.auth.Muted
import com.productexit.app.feature.auth.Success
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.InlineError
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.LocalCore
import com.productexit.app.feature.common.NavRow
import com.productexit.app.feature.common.SubPage
import com.productexit.app.feature.common.userMessage
import com.productexit.app.ui.GuideRoute
import com.productexit.app.ui.GuidesRoute
import com.productexit.app.ui.LegalRoute
import com.productexit.app.ui.LocalNavigator
import com.productexit.app.ui.Navigator
import kotlinx.coroutines.launch

internal const val SUPPORT_EMAIL = "support@productexit.com"

private class Article(val title: String, val summary: String, val open: Navigator.() -> Unit)

/** As the website lists them. */
private val articles = listOf(
    Article(
        "The deal room, step by step",
        "Deal statuses, filling in and signing agreements, signed copies, the handover checklist and the data room.",
    ) { go(GuideRoute("deal-room")) },
    Article(
        "Escrow, step by step", "What the buyer and seller each do on Escrow.com, who pays which fee, and the inspection period.",
    ) { go(GuideRoute("escrow-steps")) },
    Article("Disputes", "How to raise an issue, what support can and can’t do, and how an issue ends.") { go(GuideRoute("disputes")) },
    Article("Contacting support", "What to include, how fast we reply, and what we will never ask you for.") {
        go(GuideRoute("contacting-support"))
    },
    Article("Questions and answers", "Offers, auctions, NDAs, fees and selling. Opens the website.") { openWebsite("/help") },
    Article("All guides", "Longer reads for buyers and sellers.") { go(GuidesRoute) },
)

class LegalListViewModel(private val api: LegalApi) : ViewModel() {
    var state by mutableStateOf<Loadable<List<LegalSummary>>>(Loadable.Loading)
        private set
    var refreshing by mutableStateOf(false)
        private set

    init {
        load()
    }

    fun load() {
        if (refreshing) return
        if (state is Loadable.Failed) state = Loadable.Loading
        refreshing = state is Loadable.Loaded
        viewModelScope.launch {
            state = try {
                // A kind this version doesn't know has no page here.
                Loadable.Loaded(api.current().filter { legalKind(it.kind) != null })
            } catch (e: ApiException) {
                (state as? Loadable.Loaded)?.copy(refreshError = e.userMessage()) ?: Loadable.Failed(e.userMessage())
            }
            refreshing = false
        }
    }
}

/** How to reach support, what to read, and the legal documents. Works signed out. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun HelpScreen() = SubPage("Help") { modifier ->
    val context = LocalContext.current
    val navigator = LocalNavigator.current
    val api = LocalCore.current.api
    val legal = viewModel { LegalListViewModel(LegalApi(api)) }
    var copied by rememberSaveable { mutableStateOf(false) }
    val copy = {
        context.copyText(SUPPORT_EMAIL)
        copied = true
    }
    PullToRefreshBox(legal.refreshing, legal::load, modifier) {
        FormColumn(Modifier.fillMaxSize()) {
            RowGroup("Contact support") {
                NavRow("Email support", { if (!context.writeTo(SUPPORT_EMAIL)) copy() }, detail = SUPPORT_EMAIL, icon = Icons.Rounded.Email)
                NavRow("Copy the address", copy, icon = Icons.Rounded.ContentCopy)
            }
            Success("Address copied.".takeIf { copied })
            Muted(
                "Include your account email and any listing or deal reference. We aim to reply within one business day. " +
                    "We will never ask for your password, a two-factor code or card details.",
            )
            RowGroup("Guides") { articles.forEach { NavRow(it.title, { it.open(navigator) }, detail = it.summary) } }
            when (val state = legal.state) {
                Loadable.Loading -> Working("Loading the legal documents")
                is Loadable.Failed -> InlineError(state.message, legal::load)
                is Loadable.Loaded -> {
                    if (state.value.isEmpty()) Muted("No legal documents are published yet.")
                    else RowGroup("Legal") {
                        state.value.forEach { document ->
                            NavRow(document.title, { legalKind(document.kind)?.let { navigator.go(LegalRoute(it)) } })
                        }
                    }
                    state.refreshError?.let { Muted("This may be out of date. $it") }
                }
            }
        }
    }
}

/** False when there is no mail app. */
private fun Context.writeTo(address: String): Boolean = try {
    startActivity(Intent(Intent.ACTION_SENDTO, "mailto:$address".toUri()))
    true
} catch (_: ActivityNotFoundException) {
    false
}

/** @param secret keeps it out of the preview Android shows of what was copied. */
internal fun Context.copyText(text: String, secret: Boolean = false) {
    val clip = ClipData.newPlainText("Product Exit", text)
    if (secret) {
        val key = if (Build.VERSION.SDK_INT >= 33) ClipDescription.EXTRA_IS_SENSITIVE else "android.content.extra.IS_SENSITIVE"
        clip.description.extras = PersistableBundle().apply { putBoolean(key, true) }
    }
    getSystemService(ClipboardManager::class.java).setPrimaryClip(clip)
}
