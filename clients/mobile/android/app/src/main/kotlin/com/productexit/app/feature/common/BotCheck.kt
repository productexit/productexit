package com.productexit.app.feature.common

import android.annotation.SuppressLint
import android.graphics.Color
import android.os.Handler
import android.os.Looper
import android.view.ViewGroup
import android.webkit.JavascriptInterface
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.productexit.app.core.net.ApiException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

/** What the bot check is for. The server refuses a token made for something else. As in `server/internal/turnstile`. */
enum class BotCheckAction(val wire: String) {
    Login("login"),
    Signup("signup"),
    Valuation("valuation"),
    ValuationReport("valuation_report"),
    Newsletter("newsletter"),
}

/**
 * Where a form's bot check (Cloudflare Turnstile) has got to. Make one per form in its ViewModel, show it with
 * [BotCheckView], and send [token] when [allowsSubmit]. Then [reset]: a token works once.
 *
 * @param siteKey `SettingsRepository::botCheckKey`.
 */
class BotCheck(val action: BotCheckAction, private val siteKey: suspend () -> String?) {
    enum class Phase { Loading, Off, On, Unavailable }

    data class State(
        val phase: Phase = Phase.Loading,
        val siteKey: String? = null,
        val problem: String? = null,
        /** The widget couldn't load or run. */
        val failed: Boolean = false,
        /** Changes when the widget must start again. */
        val round: Int = 0,
    )

    private val _state = MutableStateFlow(State())
    val state: StateFlow<State> = _state.asStateFlow()

    /** Null until the check is passed, and always when the server has none. */
    @Volatile
    var token: String? = null
        private set

    /** Finds out whether the server has a bot check. */
    suspend fun load() {
        if (_state.value.phase == Phase.On) return
        _state.update { it.copy(phase = Phase.Loading, problem = null) }
        try {
            val key = siteKey()
            _state.update { it.copy(phase = if (key == null) Phase.Off else Phase.On, siteKey = key) }
        } catch (e: ApiException) {
            _state.update { it.copy(phase = Phase.Unavailable, problem = e.userMessage()) }
        }
    }

    /** Whether to send the form now. Says why in [State.problem] when not. */
    fun allowsSubmit(): Boolean {
        val now = _state.value
        val problem = when (now.phase) {
            Phase.Off -> null
            Phase.On -> when {
                token != null -> null
                now.failed -> COULD_NOT_LOAD
                else -> "Complete the bot check, then try again."
            }
            Phase.Loading -> "The bot check is still loading. Try again in a moment."
            Phase.Unavailable -> COULD_NOT_LOAD
        }
        _state.update { it.copy(problem = problem) }
        return problem == null
    }

    internal fun passed(value: String) {
        if (value.isEmpty()) return
        token = value
        _state.update { it.copy(failed = false, problem = null) }
    }

    /** The widget makes another token by itself. */
    internal fun expired() {
        token = null
    }

    internal fun broke() {
        token = null
        _state.update { it.copy(failed = true, problem = COULD_NOT_LOAD) }
    }

    /** A new widget, for a new token. */
    fun reset() {
        token = null
        _state.update { it.copy(failed = false, problem = null, round = it.round + 1) }
    }

    private companion object {
        const val COULD_NOT_LOAD = "The bot check couldn't load. Try it again."
    }
}

/** Shows the bot check, or nothing when the server has none. */
@Composable
fun BotCheckView(check: BotCheck, siteUrl: String, onRetryLoad: () -> Unit, modifier: Modifier = Modifier) {
    val state by check.state.collectAsStateWithLifecycle()
    LaunchedEffect(check) { check.load() }
    when (state.phase) {
        BotCheck.Phase.Off -> Unit
        BotCheck.Phase.Loading -> CircularProgressIndicator(modifier.semantics { contentDescription = "Loading the bot check" })
        BotCheck.Phase.Unavailable -> Retry(onRetryLoad)
        BotCheck.Phase.On -> {
            key(state.round) { Widget(state.siteKey.orEmpty(), check, siteUrl, modifier) }
            if (state.failed) Retry(check::reset)
        }
    }
    ErrorText(state.problem)
}

@Composable
private fun Retry(onClick: () -> Unit) {
    TextButton(onClick, Modifier.heightIn(min = 48.dp)) { Text("Try the bot check again") }
}

/** Calls arrive on a WebView thread. */
private class Bridge(private val check: BotCheck) {
    private val main = Handler(Looper.getMainLooper())

    @JavascriptInterface
    fun post(type: String, value: String) {
        main.post {
            when (type) {
                "token" -> check.passed(value)
                "expired" -> check.expired()
                "failed" -> check.broke()
            }
        }
    }
}

@SuppressLint("SetJavaScriptEnabled")
@Composable
private fun Widget(siteKey: String, check: BotCheck, siteUrl: String, modifier: Modifier) {
    val browser = Browser(LocalContext.current)
    AndroidView(
        factory = { context ->
            WebView(context).apply {
                layoutParams = ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
                setBackgroundColor(Color.TRANSPARENT)
                settings.javaScriptEnabled = true
                settings.domStorageEnabled = true
                settings.allowFileAccess = false
                settings.allowContentAccess = false
                webViewClient = object : WebViewClient() {
                    // The widget's own frames may load; a link in it opens outside and must not replace it.
                    override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                        if (!request.isForMainFrame) return false
                        browser.openOutside(request.url.toString())
                        return true
                    }

                    override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
                        check.broke()
                        return true
                    }
                }
                addJavascriptInterface(Bridge(check), "ProductExit")
                // With the server's origin as its base: Cloudflare checks the host against the key's.
                loadDataWithBaseURL(siteUrl, botCheckPage(siteKey, check.action), "text/html", "utf-8", null)
            }
        },
        onRelease = {
            it.removeJavascriptInterface("ProductExit")
            it.stopLoading()
            it.destroy()
        },
        // The widget is 65 high.
        modifier = modifier.fillMaxWidth().height(72.dp),
    )
}

/** @param siteKey letters, digits, `-` and `_` only: `SettingsRepository.botCheckKey` checks. */
internal fun botCheckPage(siteKey: String, action: BotCheckAction): String = """
<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Bot check</title></head>
<body style="margin:0"><div id="widget"></div>
<script>
function post(type, value) { ProductExit.post(type, value || ''); }
function ready() {
  turnstile.render('#widget', {
    sitekey: '$siteKey', action: '${action.wire}', size: 'flexible', theme: 'light',
    callback: function (token) { post('token', token); },
    'expired-callback': function () { post('expired'); },
    'error-callback': function () { post('failed'); }
  });
}
</script>
<script src="https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit&onload=ready" onerror="post('failed')"></script>
</body></html>
""".trim()
