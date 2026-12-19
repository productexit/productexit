package com.productexit.app

import android.content.Context
import android.os.SystemClock
import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.HttpTransport
import com.productexit.app.core.session.AuthApi
import com.productexit.app.core.session.EncryptedTokenStore
import com.productexit.app.core.session.KeystoreCipher
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.feature.browse.ListingRepository
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import okhttp3.HttpUrl.Companion.toHttpUrl

/** Everything that lives as long as the app, wired by hand. Add a new repository here. */
class AppContainer(context: Context) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)

    private val transport = HttpTransport(
        client = HttpTransport.client(),
        baseUrl = BuildConfig.API_BASE_URL.toHttpUrl(),
        userAgent = "ProductExit-Android/${BuildConfig.VERSION_NAME}",
    )

    val session = SessionRepository(
        auth = AuthApi(transport),
        store = EncryptedTokenStore(
            file = File(context.noBackupFilesDir, "session"),
            cipher = KeystoreCipher(alias = "session", context = BuildConfig.API_BASE_URL),
        ),
        scope = scope,
        clock = SystemClock::elapsedRealtime,
    )

    private val api = ApiClient(transport, session)

    val listings = ListingRepository(api)
}
