package com.productexit.app.feature.listing

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Color as AndroidColor
import android.graphics.pdf.PdfRenderer
import android.os.ParcelFileDescriptor
import androidx.compose.foundation.Image
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.rememberTransformableState
import androidx.compose.foundation.gestures.transformable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.Share
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.productexit.app.feature.common.FullScreenDialog
import com.productexit.app.feature.common.Loading
import com.productexit.app.feature.common.LocalCore
import com.productexit.app.feature.common.Message
import com.productexit.app.feature.common.RemoteImage
import com.productexit.app.feature.common.SubPage
import java.io.File
import java.io.IOException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

/** A file shown by the app itself, so that no other app gets it: a PDF, a picture or plain text. */
@Composable
fun FileContent(ready: ReadyFile, name: String, modifier: Modifier = Modifier) = when {
    ready.contentType == "application/pdf" -> PdfPages(ready.file, modifier)
    ready.contentType.startsWith("image/") -> Picture(ready.file, name, modifier)
    ready.contentType.startsWith("text/") || ready.contentType == "application/json" -> PlainText(ready.file, modifier)
    else -> CannotShow(modifier)
}

/** Opens a file that is [ready], once: in the phone's own app for its type, or here when there is none. */
@Composable
fun OpenFile(ready: ReadyFile?, onOpened: (worked: Boolean) -> Unit) {
    val files = LocalCore.current.files
    val context = LocalContext.current
    var here by remember { mutableStateOf<ReadyFile?>(null) }
    LaunchedEffect(ready) {
        if (ready == null) return@LaunchedEffect
        val worked = files.view(context, ready.file, ready.contentType) || when {
            ready.showsHere -> true.also { here = ready }
            // A spreadsheet with nothing to read it: they can still save it or send it on.
            else -> files.share(context, ready.file, ready.contentType)
        }
        onOpened(worked)
    }
    here?.let { file -> FileDialog(file) { here = null } }
}

@Composable
private fun FileDialog(ready: ReadyFile, onClose: () -> Unit) {
    val files = LocalCore.current.files
    val context = LocalContext.current
    FullScreenDialog(onClose) {
        SubPage(
            ready.file.name, onBack = onClose,
            actions = {
                IconButton({ files.share(context, ready.file, ready.contentType) }) { Icon(Icons.Rounded.Share, "Share") }
            },
        ) { FileContent(ready, ready.file.name, it) }
    }
}

private val ReadyFile.showsHere: Boolean
    get() = contentType == "application/pdf" || contentType == "application/json" ||
        contentType.startsWith("image/") || contentType.startsWith("text/")

@Composable
private fun CannotShow(modifier: Modifier) =
    Message("This file can't be shown here", "Open the data room on the website to read it.", modifier)

@Composable
private fun PlainText(file: File, modifier: Modifier) {
    val text by produceState<String?>(null, file) {
        // A screen can't lay out megabytes of text.
        value = withContext(Dispatchers.IO) { file.inputStream().use { it.readNBytesCompat(MAX_TEXT_BYTES) }.decodeToString() }
    }
    val shown = text ?: return Loading(modifier)
    Text(shown, modifier.verticalScroll(rememberScrollState()).padding(pagePadding), style = MaterialTheme.typography.bodyMedium)
}

@Composable
private fun Picture(file: File, name: String, modifier: Modifier) {
    val picture by produceState<Result<ImageBitmap>?>(null, file) {
        value = withContext(Dispatchers.IO) { runCatching { checkNotNull(decode(file)).asImageBitmap() } }
    }
    when (val now = picture) {
        null -> Loading(modifier)
        else -> now.fold(
            { Image(it, name, modifier.padding(pagePadding), contentScale = ContentScale.Fit) },
            { CannotShow(modifier) },
        )
    }
}

private fun decode(file: File): Bitmap? {
    val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
    BitmapFactory.decodeFile(file.path, bounds)
    var sample = 1
    while (maxOf(bounds.outWidth, bounds.outHeight) / sample > MAX_PIXELS) sample *= 2
    return BitmapFactory.decodeFile(file.path, BitmapFactory.Options().apply { inSampleSize = sample })
}

/** Draws a PDF a page at a time. Android allows one open page, so they take turns. */
private class PdfFile(file: File) {
    private val renderer = PdfRenderer(ParcelFileDescriptor.open(file, ParcelFileDescriptor.MODE_READ_ONLY))
    private val turn = Mutex()
    private var closed = false
    val pages: Int = renderer.pageCount

    suspend fun draw(index: Int, width: Int): Bitmap? = withContext(Dispatchers.IO) {
        turn.withLock {
            if (closed) return@withLock null
            renderer.openPage(index).use { page ->
                val height = (width.toLong() * page.height / page.width).toInt().coerceIn(1, MAX_PIXELS * 2)
                Bitmap.createBitmap(width, height, Bitmap.Config.ARGB_8888).also {
                    it.eraseColor(AndroidColor.WHITE) // a page has no background of its own
                    page.render(it, null, null, PdfRenderer.Page.RENDER_MODE_FOR_DISPLAY)
                }
            }
        }
    }

    suspend fun close() = turn.withLock {
        closed = true
        renderer.close()
    }
}

@Composable
fun PdfPages(file: File, modifier: Modifier = Modifier) {
    val pdf by produceState<Result<PdfFile>?>(null, file) {
        val opened = withContext(Dispatchers.IO) { runCatching { PdfFile(file) } }
        value = opened
        try {
            kotlinx.coroutines.awaitCancellation()
        } finally {
            withContext(kotlinx.coroutines.NonCancellable) { opened.getOrNull()?.close() }
        }
    }
    val shown = (pdf ?: return Loading(modifier)).getOrNull() ?: return CannotShow(modifier)
    LazyColumn(modifier, verticalArrangement = Arrangement.spacedBy(12.dp)) {
        items(shown.pages) { index ->
            val page by produceState<Bitmap?>(null, shown, index) {
                value = try { shown.draw(index, PAGE_WIDTH) } catch (_: IOException) { null } catch (_: IllegalStateException) { null }
            }
            val label = "Page ${index + 1} of ${shown.pages}"
            when (val bitmap = page) {
                null -> Box(Modifier.fillMaxWidth().aspectRatio(0.77f)) { Loading(Modifier.fillMaxSize()) }
                else -> Image(bitmap.asImageBitmap(), label, Modifier.fillMaxWidth(), contentScale = ContentScale.FillWidth)
            }
        }
    }
}

/** The photos, full screen. Pinch or double-tap to zoom. */
@Composable
fun PhotoViewer(urls: List<String>, name: String, first: Int, onClose: () -> Unit) {
    Dialog(onClose, DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = true)) {
        Surface(Modifier.fillMaxSize(), color = Color.Black, contentColor = Color.White) {
            val pager = rememberPagerState(first) { urls.size }
            var zoomed by remember { mutableStateOf(false) }
            Box(Modifier.fillMaxSize()) {
                HorizontalPager(pager, Modifier.fillMaxSize(), userScrollEnabled = !zoomed) { index ->
                    Zoomable(isShown = pager.currentPage == index, onZoom = { zoomed = it }) {
                        RemoteImage(urls[index], "Photo ${index + 1} of ${urls.size} of $name", Modifier.fillMaxSize(), ContentScale.Fit) {
                            // While it loads, and when it can't.
                            Box(Modifier.fillMaxSize(), Alignment.Center) { Text("Photo ${index + 1}") }
                        }
                    }
                }
                Text(
                    "${pager.currentPage + 1} of ${urls.size}",
                    Modifier.align(Alignment.TopCenter).padding(16.dp),
                    style = MaterialTheme.typography.titleSmall,
                )
                IconButton(onClose, Modifier.align(Alignment.TopEnd).padding(4.dp)) { Icon(Icons.Rounded.Close, "Close") }
            }
        }
    }
}

@Composable
private fun Zoomable(isShown: Boolean, onZoom: (Boolean) -> Unit, content: @Composable () -> Unit) {
    var scale by remember { mutableFloatStateOf(1f) }
    var offset by remember { mutableStateOf(Offset.Zero) }
    fun zoom(to: Float) {
        scale = to.coerceIn(1f, 5f)
        if (scale == 1f) offset = Offset.Zero
        onZoom(scale > 1f)
    }
    DisposableEffect(isShown) {
        if (!isShown) {
            scale = 1f
            offset = Offset.Zero
        }
        onDispose {}
    }
    val transform = rememberTransformableState { by, pan, _ ->
        zoom(scale * by)
        if (scale > 1f) offset += pan * scale
    }
    Box(
        Modifier.fillMaxSize()
            .pointerInput(Unit) { detectTapGestures(onDoubleTap = { zoom(if (scale > 1f) 1f else 2.5f) }) }
            .transformable(transform, canPan = { scale > 1f })
            .semantics {
                customActions = listOf(
                    CustomAccessibilityAction(if (scale > 1f) "Zoom out" else "Zoom in") {
                        zoom(if (scale > 1f) 1f else 2.5f)
                        true
                    },
                )
            }
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
                // Never past the picture's edge.
                translationX = offset.x.coerceIn(-size.width * (scale - 1) / 2, size.width * (scale - 1) / 2)
                translationY = offset.y.coerceIn(-size.height * (scale - 1) / 2, size.height * (scale - 1) / 2)
            },
    ) { content() }
}

/** `InputStream.readNBytes` came with Android 13. */
internal fun java.io.InputStream.readNBytesCompat(limit: Int): ByteArray {
    val out = java.io.ByteArrayOutputStream()
    val buffer = ByteArray(16 * 1024)
    while (out.size() < limit) {
        val count = read(buffer, 0, minOf(buffer.size, limit - out.size()))
        if (count < 0) break
        out.write(buffer, 0, count)
    }
    return out.toByteArray()
}

private const val MAX_PIXELS = 2048
private const val PAGE_WIDTH = 1400
private const val MAX_TEXT_BYTES = 200_000
