// Used only before Android 9, on JPEGs, to read which way up a photo is: not worth a library.
@file:SuppressLint("ExifInterface")

package com.productexit.app.feature.inbox

import android.annotation.SuppressLint
import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.ImageDecoder
import android.graphics.Matrix
import android.media.ExifInterface
import android.net.Uri
import android.os.Build
import android.provider.OpenableColumns
import androidx.core.graphics.createBitmap
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.io.InputStream
import java.nio.ByteBuffer
import kotlin.math.max
import kotlin.math.roundToInt
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/** The longest side of a photo that is sent. */
private const val PHOTO_SIDE = 4096

/** The longest side of a picture in a message. */
private const val THUMBNAIL_SIDE = 600

/** A picture for a message, or null when these bytes aren't one. */
suspend fun thumbnail(bytes: ByteArray): Bitmap? = withContext(Dispatchers.Default) { decode(bytes, THUMBNAIL_SIDE) }

/**
 * A photo from the library or the camera, sent as a JPEG with nothing in it but the picture: where and when it was
 * taken stays on the phone.
 */
fun pickedPhoto(context: Context, uri: Uri, name: String) = PickedFile(
    name = name,
    size = null,
    contentType = "image/jpeg",
    unreadable = "That isn't a photo this app can open. Choose another one.",
) {
    withContext(Dispatchers.IO) {
        val bytes = context.read(uri) { it.readBytes() } ?: return@withContext null
        decode(bytes, PHOTO_SIDE)?.let(::jpeg)
    }
}

/** A file from the system's picker. Its size is asked first, so that a large one is never read into memory. */
suspend fun pickedFile(context: Context, uri: Uri): PickedFile = withContext(Dispatchers.IO) {
    var name: String? = null
    var size: Long? = null
    try {
        context.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE), null, null, null)?.use {
            if (it.moveToFirst()) {
                name = it.getString(0)
                size = if (it.isNull(1)) null else it.getLong(1)
            }
        }
    } catch (_: RuntimeException) {
        // The app that holds it may fail in any way. The name and size are then unknown.
    }
    val type = context.contentResolver.getType(uri) ?: "application/octet-stream"
    PickedFile(name ?: uri.lastPathSegment ?: "file", size, type) {
        withContext(Dispatchers.IO) { context.read(uri) { it.readAtMost(Composer.MAX_FILE_BYTES + 1) } }
    }
}

/** Writes [bytes] where the person chose to save them. */
suspend fun writeTo(context: Context, uri: Uri, bytes: ByteArray): Boolean = withContext(Dispatchers.IO) {
    try {
        context.contentResolver.openOutputStream(uri)?.use { it.write(bytes) } != null
    } catch (_: IOException) {
        false
    } catch (_: SecurityException) {
        false
    }
}

private fun Context.read(uri: Uri, take: (InputStream) -> ByteArray): ByteArray? = try {
    contentResolver.openInputStream(uri)?.use(take)
} catch (_: IOException) {
    null
} catch (_: SecurityException) {
    null
}

internal fun InputStream.readAtMost(limit: Int): ByteArray {
    val out = ByteArrayOutputStream()
    val buffer = ByteArray(64 * 1024)
    while (out.size() < limit) {
        val count = read(buffer, 0, minOf(buffer.size, limit - out.size()))
        if (count < 0) break
        out.write(buffer, 0, count)
    }
    return out.toByteArray()
}

/** Upright, and no side longer than [side]. */
private fun decode(bytes: ByteArray, side: Int): Bitmap? = try {
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
        ImageDecoder.decodeBitmap(ImageDecoder.createSource(ByteBuffer.wrap(bytes))) { decoder, info, _ ->
            val scale = side.toFloat() / max(info.size.width, info.size.height)
            if (scale < 1) {
                decoder.setTargetSize(max(1, (info.size.width * scale).roundToInt()), max(1, (info.size.height * scale).roundToInt()))
            }
            decoder.allocator = ImageDecoder.ALLOCATOR_SOFTWARE
        }
    } else {
        decodeOld(bytes, side)
    }
} catch (_: IOException) {
    null
}

private fun decodeOld(bytes: ByteArray, side: Int): Bitmap? {
    val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
    BitmapFactory.decodeByteArray(bytes, 0, bytes.size, bounds)
    val longest = max(bounds.outWidth, bounds.outHeight)
    if (longest <= 0) return null
    var sample = 1
    while (longest / (sample * 2) >= side) sample *= 2
    val rough = BitmapFactory.decodeByteArray(bytes, 0, bytes.size, BitmapFactory.Options().apply { inSampleSize = sample }) ?: return null
    val matrix = Matrix()
    val scale = side.toFloat() / max(rough.width, rough.height)
    if (scale < 1) matrix.postScale(scale, scale)
    when (ExifInterface(bytes.inputStream()).getAttributeInt(ExifInterface.TAG_ORIENTATION, ExifInterface.ORIENTATION_NORMAL)) {
        ExifInterface.ORIENTATION_FLIP_HORIZONTAL -> matrix.postScale(-1f, 1f)
        ExifInterface.ORIENTATION_ROTATE_180 -> matrix.postRotate(180f)
        ExifInterface.ORIENTATION_FLIP_VERTICAL -> matrix.postScale(1f, -1f)
        ExifInterface.ORIENTATION_TRANSPOSE -> { matrix.postRotate(90f); matrix.postScale(-1f, 1f) }
        ExifInterface.ORIENTATION_ROTATE_90 -> matrix.postRotate(90f)
        ExifInterface.ORIENTATION_TRANSVERSE -> { matrix.postRotate(270f); matrix.postScale(-1f, 1f) }
        ExifInterface.ORIENTATION_ROTATE_270 -> matrix.postRotate(270f)
    }
    return Bitmap.createBitmap(rough, 0, 0, rough.width, rough.height, matrix, true)
}

private fun jpeg(bitmap: Bitmap): ByteArray {
    // A JPEG has no transparency: without this it would turn black.
    val opaque = if (!bitmap.hasAlpha()) bitmap else createBitmap(bitmap.width, bitmap.height).also {
        Canvas(it).apply {
            drawColor(Color.WHITE)
            drawBitmap(bitmap, 0f, 0f, null)
        }
    }
    return ByteArrayOutputStream().also { opaque.compress(Bitmap.CompressFormat.JPEG, 85, it) }.toByteArray()
}
