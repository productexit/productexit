package com.productexit.app.core

import android.content.Context
import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.core.session.SessionState
import com.productexit.app.model.User
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map

/** What every feature is built from. It holds no feature's code. */
class Core(
    /** The application, never an activity. */
    val context: Context,
    /** Lives as long as the app. */
    val scope: CoroutineScope,
    val session: SessionRepository,
    val api: ApiClient,
    /** The website, which is also the API's origin, such as `https://productexit.com`. No slash at the end. */
    val siteUrl: String,
    /** Milliseconds that keep counting while the phone sleeps. */
    val clock: () -> Long,
) {
    val settings = SettingsRepository(api, clock)
    val currency = DisplayCurrency()
    val files = OpenedFiles(context)

    val user: User? get() = (session.state.value as? SessionState.SignedIn)?.user

    /** Who is signed in, or null. Key anything personal on it. */
    val userId: Flow<String?> = session.state.userId()

    /** An image the API names: a path on its host, or a full https address. Null for anything else, such as an empty one. */
    fun imageUrl(text: String?): String? = when {
        text.isNullOrEmpty() -> null
        text.startsWith("/") && !text.startsWith("//") -> siteUrl + text
        text.startsWith("https://") -> text
        else -> null
    }
}

fun StateFlow<SessionState>.userId(): Flow<String?> = map { (it as? SessionState.SignedIn)?.user?.id }.distinctUntilChanged()
