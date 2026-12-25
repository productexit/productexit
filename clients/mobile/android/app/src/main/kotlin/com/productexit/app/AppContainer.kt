package com.productexit.app

import android.content.Context
import android.os.SystemClock
import com.productexit.app.core.Core
import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.HttpTransport
import com.productexit.app.core.session.AuthApi
import com.productexit.app.core.session.EncryptedTokenStore
import com.productexit.app.core.session.KeystoreCipher
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.feature.account.AccountModule
import com.productexit.app.feature.auth.AuthModule
import com.productexit.app.feature.blocks.BlocksModule
import com.productexit.app.feature.browse.BrowseModule
import com.productexit.app.feature.inbox.InboxModule
import com.productexit.app.feature.listing.ListingModule
import com.productexit.app.feature.offers.OffersModule
import com.productexit.app.feature.pages.PagesModule
import com.productexit.app.feature.saved.SavedModule
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.launch
import okhttp3.HttpUrl.Companion.toHttpUrl

/** Everything that lives as long as the app, wired by hand. A feature's own objects are in its module. */
class AppContainer(context: Context) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)

    private val transport = HttpTransport(
        client = HttpTransport.client(),
        baseUrl = BuildConfig.API_BASE_URL.toHttpUrl(),
        userAgent = "ProductExit-Android/${BuildConfig.VERSION_NAME}",
    )

    private val session = SessionRepository(
        auth = AuthApi(transport),
        store = EncryptedTokenStore(
            file = File(context.noBackupFilesDir, "session"),
            cipher = KeystoreCipher(alias = "session", context = BuildConfig.API_BASE_URL),
        ),
        scope = scope,
        clock = SystemClock::elapsedRealtime,
    )

    val core = Core(
        context.applicationContext, scope, session, ApiClient(transport, session),
        siteUrl = BuildConfig.API_BASE_URL.trimEnd('/'), clock = SystemClock::elapsedRealtime,
    )

    val blocks = BlocksModule(core)
    val saved = SavedModule(core)
    val inbox = InboxModule(core, blocks.blocks)
    val auth = AuthModule(core)
    val account = AccountModule(core, auth)
    val browse = BrowseModule(core, saved.watches)
    val offers = OffersModule(core)
    val listing = ListingModule(core, saved.watches, blocks.blocks)
    val pages = PagesModule(core, blocks.blocks)

    init {
        scope.launch {
            core.files.removeAll()
            // Nothing one person opened stays for the next.
            core.userId.drop(1).collect { core.files.removeAll() }
        }
    }
}
