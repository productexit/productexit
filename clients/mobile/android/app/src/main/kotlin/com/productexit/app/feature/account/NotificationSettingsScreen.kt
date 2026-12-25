package com.productexit.app.feature.account

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.productexit.app.feature.auth.ChoiceField
import com.productexit.app.feature.auth.Muted
import com.productexit.app.feature.auth.Notice
import com.productexit.app.feature.auth.PickerSection
import com.productexit.app.feature.auth.SearchPicker
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.LoadableContent
import com.productexit.app.feature.common.SubPage
import java.time.ZoneId
import java.util.Currency
import kotlinx.coroutines.launch

private enum class Choosing { Nothing, TimeZone, Currency }

/** Which emails they get, when, and the currency prices show in. Each change saves at once. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun NotificationSettingsScreen(module: AccountModule) =
    Personal("Emails and currency", "Sign in to choose which emails you get.") { _, _ ->
        val settings = module.settings
        val state by settings.state.collectAsStateWithLifecycle()
        var choosing by rememberSaveable { mutableStateOf(Choosing.Nothing) }
        var hasOpened by rememberSaveable { mutableStateOf(false) }
        // In the app's scope: a change they made is saved even if they leave at once.
        val save = { change: suspend NotificationSettings.() -> Unit -> module.scope.launch { settings.change() } }
        LaunchedEffect(settings) {
            if (!hasOpened) settings.clearMessages()
            hasOpened = true
            save { load() }
        }

        val current = state.value
        val close = { choosing = Choosing.Nothing }
        BackHandler(choosing != Choosing.Nothing, close)
        when (if (current == null) Choosing.Nothing else choosing) {
            Choosing.TimeZone -> ZonePicker(current?.timezone.orEmpty(), close) {
                close()
                save { setTimeZone(it) }
            }
            Choosing.Currency -> CurrencyPicker(state, close) {
                close()
                save { setCurrency(it) }
            }
            Choosing.Nothing -> SubPage(
                "Emails and currency",
                actions = {
                    if (state.saving) {
                        CircularProgressIndicator(Modifier.padding(end = 16.dp).size(20.dp).semantics { contentDescription = "Saving" }, strokeWidth = 2.dp)
                    } else if (state.saved) {
                        Text("Saved", Modifier.padding(end = 16.dp).semantics { liveRegion = LiveRegionMode.Polite })
                    }
                },
            ) { modifier ->
                val shown = state.settings
                LoadableContent(shown, { save { load() } }, modifier) { now ->
                    PullToRefreshBox((shown as? Loadable.Loaded)?.refreshing == true, { save { load() } }, modifier) {
                        FormColumn(Modifier.fillMaxSize()) {
                            (shown as? Loadable.Loaded)?.refreshError?.let { Notice("These may be out of date. $it") }
                            Notice(state.notice)
                            RowGroup("Emails") {
                                EmailKind.entries.forEach { kind ->
                                    SwitchRow(
                                        kind.title, kind.detail, kind.isOn(now), { on -> save { set(kind, on) } },
                                        Modifier.padding(horizontal = 16.dp, vertical = 12.dp),
                                    )
                                }
                            }
                            Muted(
                                "Always sent: your offer being accepted, an auction you won or sold, deal cancellations, " +
                                    "refunds and disputes, and NDA decisions.",
                            )
                            ChoiceField("Time zone", TimeZoneChoice(now.timezone).name, "", { choosing = Choosing.TimeZone })
                            Muted("Emails about saved searches go out at 09:00 there.")
                            ChoiceField("Show prices in", currencyName(now.displayCurrency), "", { choosing = Choosing.Currency })
                            Muted("Other prices are converted at the day's reference rate and marked approximate.")
                        }
                    }
                }
            }
        }
    }

@Composable
private fun ZonePicker(current: String, onBack: () -> Unit, onPick: (String) -> Unit) = SearchPicker(
    title = "Time zone",
    prompt = "Search cities",
    noMatches = "No time zone has that name. Try a large city near you.",
    name = TimeZoneChoice::name,
    sections = { text ->
        val found = TimeZoneChoice.matching(text)
        when {
            text.isBlank() -> listOf(
                PickerSection("This device", listOf(TimeZoneChoice(ZoneId.systemDefault().id))), PickerSection("All time zones", found),
            )
            found.isEmpty() -> emptyList()
            else -> listOf(PickerSection("Matches", found))
        }
    },
    onPick = { onPick(it.id) },
    onBack = onBack,
    isChosen = { it.id == current },
)

@Composable
private fun CurrencyPicker(state: NotificationSettingsState, onBack: () -> Unit, onPick: (String) -> Unit) {
    val current = state.value?.displayCurrency.orEmpty()
    // The one they have stays in the list, even when the rest didn't load.
    val all = listOf("") + (listOf(current).filter { it.isNotEmpty() && it !in state.currencies } + state.currencies)
    SearchPicker(
        title = "Show prices in",
        prompt = "Search currencies",
        noMatches = "No currency has that name.",
        name = ::currencyName,
        sections = { text ->
            val found = all.filter { currencyName(it).contains(text.trim(), ignoreCase = true) }
            if (found.isEmpty()) emptyList() else listOf(PickerSection("Currencies", found))
        },
        onPick = onPick,
        onBack = onBack,
        isChosen = { it == current },
    )
}

private fun currencyName(code: String): String = when {
    code.isEmpty() -> "Automatic"
    else -> runCatching { "$code, ${Currency.getInstance(code).displayName}" }.getOrDefault(code)
}
