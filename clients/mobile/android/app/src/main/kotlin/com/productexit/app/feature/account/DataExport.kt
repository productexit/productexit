package com.productexit.app.feature.account

import android.content.Context
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.core.content.edit
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.ErrorCode
import com.productexit.app.core.net.code
import com.productexit.app.feature.common.userMessage
import java.io.File
import java.io.IOException
import java.io.OutputStream
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** Remembers which copy was asked for, so they can leave while it is built. One person's at a time. */
interface ExportMemory {
    fun get(userId: String): String?

    /** @param id null forgets it. */
    fun set(userId: String, id: String?)
}

class SavedExportMemory(context: Context) : ExportMemory {
    private val preferences = context.getSharedPreferences("export", Context.MODE_PRIVATE)

    override fun get(userId: String): String? = preferences.getString("id", null).takeIf { preferences.getString("user", null) == userId }

    override fun set(userId: String, id: String?) = preferences.edit {
        clear()
        if (id != null) putString("user", userId).putString("id", id)
    }
}

sealed interface ExportStep {
    data object None : ExportStep
    data object Building : ExportStep

    /** A ZIP in the app's cache, to put where they choose. */
    data class Ready(val file: File) : ExportStep

    /** They have it, and it is no longer here. [DataExportViewModel.fetchAgain] brings it back. */
    data object Stored : ExportStep

    /** It is ready, and couldn't be kept here. The same goes for this. */
    data object Unstored : ExportStep
}

/** A copy of everything Product Exit holds about the person: asked for once a day, built in a few minutes, kept for a week. */
class DataExportViewModel(
    private val account: AccountApi,
    private val memory: ExportMemory,
    /** Writes the ZIP into the app's cache. */
    private val store: suspend (ByteArray) -> File,
) : ViewModel() {
    var step by mutableStateOf<ExportStep>(if (memory.get(account.userId) != null) ExportStep.Building else ExportStep.None)
        private set
    var busy by mutableStateOf(false)
        private set
    var notice by mutableStateOf<String?>(null)
        private set

    /** Theirs, which asking takes. */
    var password by mutableStateOf("")

    fun request() {
        if (busy || (step != ExportStep.None && step != ExportStep.Stored)) return
        if (password.isEmpty()) {
            notice = "Enter your password."
            return
        }
        busy = true
        notice = null
        viewModelScope.launch {
            try {
                memory.set(account.userId, account.requestExport(password))
                password = ""
                step = ExportStep.Building
            } catch (e: ApiException) {
                notice = if (e.code == ErrorCode.RATE_LIMITED) {
                    val seconds = (e as? ApiException.Http)?.retryAfterSeconds ?: 3600
                    val hours = maxOf(1, (seconds + 3599) / 3600)
                    "You asked for a copy recently. You can ask for another in ${if (hours == 1L) "an hour" else "$hours hours"}. " +
                        "The one you asked for comes by email when it's ready."
                } else {
                    e.userMessage()
                }
            } finally {
                busy = false
            }
        }
    }

    /** Asks whether it is ready until it is, then fetches it. Run it while the screen shows and [step] is `Building`. */
    suspend fun watch(sleep: suspend (Duration) -> Unit = { delay(it) }) {
        while (step == ExportStep.Building) {
            val id = memory.get(account.userId) ?: return
            try {
                val zip = account.export(id)
                notice = null
                if (zip != null) return keep(zip)
            } catch (e: ApiException) {
                if (e.code == ErrorCode.NOT_FOUND || e.code == "EXPORT_FAILED") {
                    memory.set(account.userId, null)
                    step = ExportStep.None
                    notice = e.userMessage()
                    return
                }
                notice = "Still trying. ${e.userMessage()}"
            }
            sleep(5.seconds)
        }
    }

    /** Puts the copy where they chose. */
    fun saveTo(open: () -> OutputStream?) {
        // The system may have closed the app while they chose. Then it is being fetched again.
        val file = (step as? ExportStep.Ready)?.file
        if (file == null) {
            notice = "Your copy wasn't saved. Wait until it's ready here, then save it again."
            return
        }
        if (busy) return
        busy = true
        notice = null
        viewModelScope.launch {
            try {
                withContext(Dispatchers.IO) {
                    val out = open() ?: throw IOException()
                    out.use { to -> file.inputStream().use { it.copyTo(to) } }
                }
                remove(file)
                step = ExportStep.Stored
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) { // whatever the other app's provider throws
                notice = "Your copy couldn't be saved there. Choose another place, or free up some space."
            } finally {
                busy = false
            }
        }
    }

    /** This phone has no app to choose a folder with. */
    fun cannotChoosePlace() {
        notice = "No app on this phone can save files. Use the link we email you."
    }

    /** Fetches it once more. */
    fun fetchAgain() {
        if (step != ExportStep.Stored && step != ExportStep.Unstored) return
        notice = null
        step = if (memory.get(account.userId) == null) ExportStep.None else ExportStep.Building
    }

    private suspend fun keep(zip: ByteArray) {
        step = try {
            ExportStep.Ready(store(zip))
        } catch (_: IOException) {
            notice = "Your copy is ready, but this device couldn't hold it. Free up some space, then try again."
            ExportStep.Unstored
        }
    }

    override fun onCleared() {
        (step as? ExportStep.Ready)?.let { remove(it.file) }
    }

    private fun remove(file: File) {
        file.delete()
        file.parentFile?.delete() // the folder is this file's own, and now empty
    }
}
