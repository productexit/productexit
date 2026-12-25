package com.productexit.app.core

import android.content.ActivityNotFoundException
import android.content.ClipData
import android.content.Context
import android.content.Intent
import androidx.core.content.FileProvider
import java.io.File
import java.util.UUID
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/**
 * Files the person opened: attachments, data-room files, signed copies. They sit in the app's own cache only
 * so that a viewer can read them, and go when somebody else signs in, or at the next launch.
 */
class OpenedFiles(private val context: Context) {
    private val directory = File(context.cacheDir, "opened")

    suspend fun save(name: String, bytes: ByteArray): File = withContext(Dispatchers.IO) {
        // A folder each, so two files of one name don't meet, and the viewer shows the real name.
        val folder = File(directory, UUID.randomUUID().toString()).apply { mkdirs() }
        File(folder, safeName(name)).apply { writeBytes(bytes) }
    }

    suspend fun removeAll() = withContext(Dispatchers.IO) { directory.deleteRecursively() }

    /** Shows it in whichever app reads its type. False when there is none. Give it an activity. */
    fun view(from: Context, file: File, contentType: String): Boolean {
        val intent = Intent(Intent.ACTION_VIEW).setDataAndType(uri(file), contentType).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        return start(from, intent)
    }

    /** Saves it or sends it, wherever the person picks. False when nothing can. Give it an activity. */
    fun share(from: Context, file: File, contentType: String): Boolean {
        val uri = uri(file)
        val intent = Intent(Intent.ACTION_SEND).setType(contentType).putExtra(Intent.EXTRA_STREAM, uri)
            .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        intent.clipData = ClipData.newRawUri(null, uri) // the chooser passes the permission on from here
        return start(from, Intent.createChooser(intent, null))
    }

    private fun uri(file: File) = FileProvider.getUriForFile(context, "${context.packageName}.files", file)

    private fun start(from: Context, intent: Intent): Boolean = try {
        from.startActivity(intent)
        true
    } catch (_: ActivityNotFoundException) {
        false
    }

    companion object {
        /** A file name with nothing in it that could be a path. */
        fun safeName(name: String): String =
            name.map { if (it.isISOControl() || it in "/\\:*?\"<>|") '_' else it }.joinToString("").trim().trimStart('.').takeLast(120)
                .ifEmpty { "file" }
    }
}
