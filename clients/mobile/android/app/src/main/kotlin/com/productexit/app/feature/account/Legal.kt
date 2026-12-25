package com.productexit.app.feature.account

import androidx.compose.foundation.layout.padding
import androidx.compose.material3.HorizontalDivider
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.compose.viewModel
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.isGone
import com.productexit.app.feature.auth.Muted
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.LoadableContent
import com.productexit.app.feature.common.LocalCore
import com.productexit.app.feature.common.LocalOnLink
import com.productexit.app.feature.common.MarkdownText
import com.productexit.app.feature.common.SubPage
import com.productexit.app.feature.common.userMessage
import com.productexit.app.ui.AppLink
import com.productexit.app.ui.LegalKind
import com.productexit.app.ui.LinkTarget
import com.productexit.app.ui.LocalNavigator
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import java.util.Locale
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

/** One version of a document: the one a person is asked to agree to, even if a newer one starts meanwhile. */
@Serializable data class LegalVersionRoute(val kind: LegalKind, val version: Int)

class LegalViewModel(private val api: LegalApi, private val kind: LegalKind, private val version: Int?) : ViewModel() {
    private val _state = MutableStateFlow<Loadable<LegalDocument>>(Loadable.Loading)
    val state: StateFlow<Loadable<LegalDocument>> = _state.asStateFlow()

    init {
        load()
    }

    fun load() {
        _state.value = Loadable.Loading
        viewModelScope.launch {
            _state.value = try {
                Loadable.Loaded(api.document(kind, version))
            } catch (e: ApiException) {
                Loadable.Failed(if (e.isGone) "This document isn't published." else e.userMessage(), gone = e.isGone)
            }
        }
    }
}

/** @param isInDialog over the screens, so its links can't open one of those: the documents open here instead. */
@Composable
fun LegalPage(kind: LegalKind, version: Int?, onBack: () -> Unit, isInDialog: Boolean = false) {
    if (!isInDialog) return Document(kind, version, onBack)
    val navigator = LocalNavigator.current
    // Null for the document itself.
    var linked by rememberSaveable { mutableStateOf<LegalKind?>(null) }
    val open = { url: String ->
        val target = LinkTarget.parse(url, navigator.host)
        val link = (target as? LinkTarget.InApp)?.link
        when {
            link is AppLink.Legal -> linked = link.kind
            link != null && url.startsWith("/") -> navigator.openWebsite(url)
            target is LinkTarget.External -> navigator.openUrl(url)
        }
    }
    CompositionLocalProvider(LocalOnLink provides open) {
        when (val next = linked) {
            null -> Document(kind, version, onBack)
            else -> Document(next, null, onBack = { linked = null })
        }
    }
}

@Composable
private fun Document(kind: LegalKind, version: Int?, onBack: () -> Unit) {
    val api = LocalCore.current.api
    val viewModel = viewModel(key = "legal-$kind-$version") { LegalViewModel(LegalApi(api), kind, version) }
    val state by viewModel.state.collectAsStateWithLifecycle()
    // In a dialog the ViewModel outlives the page, and with it a failure.
    LaunchedEffect(viewModel) { if (viewModel.state.value is Loadable.Failed) viewModel.load() }
    SubPage((state as? Loadable.Loaded)?.value?.title.orEmpty(), onBack) { modifier ->
        LoadableContent(state, viewModel::load, modifier) { document ->
            FormColumn(modifier) {
                MarkdownText(document.body)
                HorizontalDivider(Modifier.padding(top = 8.dp))
                Muted("Version ${document.version}, effective ${formatDay(document.effectiveAt)}")
            }
        }
    }
}

/** "December 19, 2026". */
fun formatDay(day: Instant, zone: ZoneId = ZoneId.systemDefault(), locale: Locale = Locale.getDefault()): String =
    DateTimeFormatter.ofLocalizedDate(FormatStyle.LONG).withLocale(locale).format(day.atZone(zone))
