package com.productexit.app.feature.blocks

import com.productexit.app.TestApi
import com.productexit.app.core.session.SessionState
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.setMain
import kotlinx.coroutines.withContext
import mockwebserver3.MockResponse

/** Runs [block] on one "main" thread, as a screen would, against a fake server. */
@OptIn(ExperimentalCoroutinesApi::class)
fun onMain(user: String? = "u1", block: suspend CoroutineScope.(TestApi) -> Unit) = TestApi().use { t ->
    Dispatchers.setMain(Dispatchers.Default.limitedParallelism(1))
    try {
        runBlocking {
            if (user != null) t.signIn(user)
            withContext(Dispatchers.Main) { block(t) }
        }
    } finally {
        Dispatchers.resetMain()
    }
}

/** The person leaves, and somebody else signs in. */
suspend fun TestApi.switchTo(user: String) {
    session.signOut()
    awaitState { it is SessionState.SignedOut }
    signIn(user)
}

val done = MockResponse(code = 204)
