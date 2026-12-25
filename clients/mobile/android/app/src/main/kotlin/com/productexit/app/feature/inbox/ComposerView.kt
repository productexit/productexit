package com.productexit.app.feature.inbox

import android.content.ActivityNotFoundException
import android.content.pm.PackageManager
import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts.OpenMultipleDocuments
import androidx.activity.result.contract.ActivityResultContracts.PickMultipleVisualMedia
import androidx.activity.result.contract.ActivityResultContracts.PickVisualMedia
import androidx.activity.result.contract.ActivityResultContracts.TakePicture
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.FormatListBulleted
import androidx.compose.material.icons.automirrored.rounded.InsertDriveFile
import androidx.compose.material.icons.rounded.AttachFile
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.Code
import androidx.compose.material.icons.rounded.FormatBold
import androidx.compose.material.icons.rounded.FormatItalic
import androidx.compose.material.icons.rounded.FormatListNumbered
import androidx.compose.material.icons.rounded.FormatQuote
import androidx.compose.material.icons.rounded.Image
import androidx.compose.material.icons.rounded.Link
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.core.content.FileProvider
import com.productexit.app.core.net.UploadFile
import com.productexit.app.feature.common.ErrorText
import com.productexit.app.feature.common.LocalCore
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch

/** The words with a formatting bar, the files, and Send. Why it didn't go shows here too. */
@Composable
fun ComposerView(
    composer: Composer,
    /** Outlives this view, so that turning the phone doesn't lose files being read. */
    scope: CoroutineScope,
    label: String,
    placeholder: String,
    submit: String,
    onSend: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val state = composer.state
    Column(modifier, verticalArrangement = Arrangement.spacedBy(4.dp)) {
        FormattingBar(enabled = !state.sending, onFormat = composer::format)
        OutlinedTextField(
            state.input,
            composer::edit,
            Modifier.fillMaxWidth().heightIn(min = 56.dp, max = 180.dp),
            readOnly = state.sending,
            label = { Text(label) },
            placeholder = { Text(placeholder) },
            isError = state.bodyProblem != null,
            supportingText = (state.bodyProblem ?: state.remaining?.let { "$it characters left" })?.let { { Text(it) } },
            keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences),
        )
        state.files.forEach { Chosen(it, enabled = !state.sending) { composer.remove(it) } }
        ErrorText(state.fileProblem)
        ErrorText(state.sendProblem)
        Row(Modifier.fillMaxWidth(), Arrangement.SpaceBetween, Alignment.CenterVertically) {
            Attach(composer, scope)
            Button(
                onSend,
                Modifier.heightIn(min = 48.dp).semantics {
                    if (state.sending) stateDescription = "Sending"
                    else if (!state.hasDraft) stateDescription = "Write a message or attach a file first"
                },
                enabled = state.canSend,
            ) {
                if (state.sending) CircularProgressIndicator(Modifier.size(20.dp), LocalContentColor.current, strokeWidth = 2.dp) else Text(submit)
            }
        }
    }
}

@Composable
private fun FormattingBar(enabled: Boolean, onFormat: (MarkdownFormat) -> Unit) {
    Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).semantics { contentDescription = "Formatting" }) {
        MarkdownFormat.entries.forEach { format -> IconButton({ onFormat(format) }, enabled = enabled) { Icon(format.icon, format.label) } }
    }
}

private val MarkdownFormat.icon: ImageVector
    get() = when (this) {
        MarkdownFormat.Bold -> Icons.Rounded.FormatBold
        MarkdownFormat.Italic -> Icons.Rounded.FormatItalic
        MarkdownFormat.Link -> Icons.Rounded.Link
        MarkdownFormat.BulletedList -> Icons.AutoMirrored.Rounded.FormatListBulleted
        MarkdownFormat.NumberedList -> Icons.Rounded.FormatListNumbered
        MarkdownFormat.Quote -> Icons.Rounded.FormatQuote
        MarkdownFormat.Code -> Icons.Rounded.Code
    }

@Composable
private fun Chosen(file: UploadFile, enabled: Boolean, onRemove: () -> Unit) {
    Surface(Modifier.fillMaxWidth(), RoundedCornerShape(10.dp), MaterialTheme.colorScheme.surfaceContainerHigh) {
        Row(Modifier.padding(start = 12.dp), verticalAlignment = Alignment.CenterVertically) {
            Icon(if (file.contentType.startsWith("image/")) Icons.Rounded.Image else Icons.AutoMirrored.Rounded.InsertDriveFile, null)
            Column(Modifier.weight(1f).padding(horizontal = 8.dp, vertical = 4.dp)) {
                Text(file.name, maxLines = 1, overflow = TextOverflow.MiddleEllipsis, style = MaterialTheme.typography.bodyMedium)
                Text(fileSize(file.bytes.size.toLong()), style = MaterialTheme.typography.bodySmall)
            }
            IconButton(onRemove, enabled = enabled) { Icon(Icons.Rounded.Close, "Remove ${file.name}") }
        }
    }
}

/** Attach, with the system's own camera, photo and file pickers. None of them needs a permission. */
@Composable
private fun Attach(composer: Composer, scope: CoroutineScope) {
    // The application: reading may outlive the activity.
    val context = LocalContext.current.applicationContext
    val files = LocalCore.current.files
    val starting = rememberCoroutineScope()
    val state = composer.state
    var open by remember { mutableStateOf(false) }
    /** Where the camera writes. It is still needed when the camera app pushed this one out of memory. */
    var shot by rememberSaveable { mutableStateOf<String?>(null) }

    fun addPhotos(uris: List<Uri>, then: () -> Unit = {}) {
        scope.launch {
            composer.add(uris.map { pickedPhoto(context, it, composer.nextPhotoName()) })
            then()
        }
    }

    val photos = rememberLauncherForActivityResult(PickMultipleVisualMedia(Composer.MAX_FILES)) { addPhotos(it) }
    val documents = rememberLauncherForActivityResult(OpenMultipleDocuments()) { uris ->
        scope.launch { composer.add(uris.map { pickedFile(context, it) }) }
    }
    val camera = rememberLauncherForActivityResult(TakePicture()) { taken ->
        val file = shot?.let(::File)
        shot = null
        when {
            !taken || file == null -> file?.delete()
            // Android ended the app behind the camera, and a new launch empties the folder.
            !file.exists() -> composer.couldNotAdd("The photo wasn't kept. Take it again.")
            else -> addPhotos(listOf(Uri.fromFile(file))) { file.delete() }
        }
    }

    fun start(launch: () -> Unit) {
        open = false
        try {
            launch()
        } catch (_: ActivityNotFoundException) {
            composer.couldNotAdd("No app on this phone can do that.")
        }
    }

    Box {
        TextButton({ open = true }, Modifier.heightIn(min = 48.dp), enabled = !state.sending && !state.reading) {
            if (state.reading) {
                CircularProgressIndicator(Modifier.size(20.dp).semantics { contentDescription = "Reading the files" }, strokeWidth = 2.dp)
            } else {
                Icon(Icons.Rounded.AttachFile, null, Modifier.padding(end = 6.dp))
                Text("Attach")
            }
        }
        DropdownMenu(open, { open = false }) {
            if (remember { context.packageManager.hasSystemFeature(PackageManager.FEATURE_CAMERA_ANY) }) {
                DropdownMenuItem({ Text("Take a photo") }, {
                    open = false
                    starting.launch {
                        val file = files.save("photo.jpg", ByteArray(0))
                        shot = file.path
                        start { camera.launch(FileProvider.getUriForFile(context, "${context.packageName}.files", file)) }
                    }
                })
            }
            DropdownMenuItem({ Text("Choose from your photos") }, { start { photos.launch(PickVisualMediaRequest(PickVisualMedia.ImageOnly)) } })
            DropdownMenuItem({ Text("Choose a file") }, { start { documents.launch(arrayOf("*/*")) } })
            Text(
                "Up to 5 files of 10 MB each",
                Modifier.padding(horizontal = 12.dp, vertical = 8.dp),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}
