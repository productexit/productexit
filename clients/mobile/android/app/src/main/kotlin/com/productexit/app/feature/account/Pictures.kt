package com.productexit.app.feature.account

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.ImageDecoder
import android.graphics.Matrix
import android.graphics.Paint
import android.graphics.RectF
import android.media.ExifInterface
import android.net.Uri
import android.os.Build
import android.provider.OpenableColumns
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.nio.ByteBuffer
import kotlin.math.sqrt

/** Reads pictures. Behind an interface because tests on the Mac have no Android graphics. */
interface Pictures {
    fun recognizes(bytes: ByteArray): Boolean

    /** The right way up, and made smaller when it has more than [maxPixels]. Null when it can't be drawn. */
    fun decode(bytes: ByteArray, maxPixels: Long): Picture?
}

/** Written out, it is the picture alone: when and where it was taken stay on the phone. */
interface Picture {
    fun png(): ByteArray?

    /** On white, behind a transparent picture. */
    fun jpeg(quality: Int): ByteArray?
}

class BitmapPicture(val bitmap: Bitmap) : Picture {
    override fun png() = bitmap.encoded(Bitmap.CompressFormat.PNG, 100)

    override fun jpeg(quality: Int): ByteArray? = square(RectF(0f, 0f, bitmap.width.toFloat(), bitmap.height.toFloat()), bitmap.width, bitmap.height, quality)

    /** The part of the picture inside [from], drawn at [width] by [height]. */
    fun square(from: RectF, width: Int, height: Int, quality: Int): ByteArray? = try {
        val drawn = Bitmap.createBitmap(width, height, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(drawn)
        canvas.drawColor(Color.WHITE)
        val matrix = Matrix().apply { setRectToRect(from, RectF(0f, 0f, width.toFloat(), height.toFloat()), Matrix.ScaleToFit.FILL) }
        canvas.drawBitmap(bitmap, matrix, Paint(Paint.FILTER_BITMAP_FLAG))
        drawn.encoded(Bitmap.CompressFormat.JPEG, quality).also { drawn.recycle() }
    } catch (_: OutOfMemoryError) {
        null
    }

    private fun Bitmap.encoded(format: Bitmap.CompressFormat, quality: Int): ByteArray? = try {
        ByteArrayOutputStream().takeIf { compress(format, quality, it) }?.toByteArray()
    } catch (_: OutOfMemoryError) {
        null
    }
}

object AndroidPictures : Pictures {
    override fun recognizes(bytes: ByteArray) = bounds(bytes).outMimeType?.startsWith("image/") == true

    override fun decode(bytes: ByteArray, maxPixels: Long): BitmapPicture? = try {
        val bitmap = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) decodeNew(bytes, maxPixels) else decodeOld(bytes, maxPixels)
        bitmap?.let(::BitmapPicture)
    } catch (_: IOException) {
        null
    } catch (_: OutOfMemoryError) {
        null
    }

    private fun bounds(bytes: ByteArray) = BitmapFactory.Options().apply {
        inJustDecodeBounds = true
        BitmapFactory.decodeByteArray(bytes, 0, bytes.size, this)
    }

    private fun shrink(width: Int, height: Int, maxPixels: Long): Double =
        minOf(1.0, sqrt(maxPixels.toDouble() / (width.toLong() * height)))

    @androidx.annotation.RequiresApi(Build.VERSION_CODES.P)
    private fun decodeNew(bytes: ByteArray, maxPixels: Long): Bitmap =
        ImageDecoder.decodeBitmap(ImageDecoder.createSource(ByteBuffer.wrap(bytes))) { decoder, info, _ ->
            decoder.allocator = ImageDecoder.ALLOCATOR_SOFTWARE // or it couldn't be drawn on
            val scale = shrink(info.size.width, info.size.height, maxPixels)
            decoder.setTargetSize((info.size.width * scale).toInt().coerceAtLeast(1), (info.size.height * scale).toInt().coerceAtLeast(1))
        }

    /** Before Android 9, which has no decoder that turns a photo the right way up. */
    private fun decodeOld(bytes: ByteArray, maxPixels: Long): Bitmap? {
        val size = bounds(bytes)
        if (size.outWidth <= 0) return null
        var sample = 1
        while (size.outWidth.toLong() / sample * (size.outHeight / sample) > maxPixels) sample *= 2
        val bitmap = BitmapFactory.decodeByteArray(bytes, 0, bytes.size, BitmapFactory.Options().apply { inSampleSize = sample }) ?: return null
        val turn = Matrix()
        val orientation = try {
            ExifInterface(bytes.inputStream()).getAttributeInt(ExifInterface.TAG_ORIENTATION, ExifInterface.ORIENTATION_NORMAL)
        } catch (_: IOException) {
            ExifInterface.ORIENTATION_NORMAL
        }
        when (orientation) {
            ExifInterface.ORIENTATION_ROTATE_90 -> turn.postRotate(90f)
            ExifInterface.ORIENTATION_ROTATE_180 -> turn.postRotate(180f)
            ExifInterface.ORIENTATION_ROTATE_270 -> turn.postRotate(270f)
            else -> return bitmap
        }
        return Bitmap.createBitmap(bitmap, 0, 0, bitmap.width, bitmap.height, turn, true)
    }
}

/** Reads what the system's picker handed over, and no more of it than could be used. */
fun readPicked(context: Context, uri: Uri, name: String? = null): PickedFile {
    val resolver = context.contentResolver
    try {
        val shown = name ?: resolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use {
            if (it.moveToFirst()) it.getString(0) else null
        }
        val isPicture = resolver.getType(uri)?.startsWith("image/") ?: true
        val limit = if (isPicture) StatementFile.MAX_PICTURE_BYTES else StatementFile.MAX_BYTES
        val size = resolver.openAssetFileDescriptor(uri, "r")?.use { it.length } ?: -1
        if (size > limit) throw StatementProblem.tooLarge(size)
        val out = ByteArrayOutputStream(if (size > 0) size.toInt() else 64 * 1024)
        val input = resolver.openInputStream(uri) ?: throw StatementProblem(StatementProblem.UNREADABLE)
        input.use {
            val buffer = ByteArray(64 * 1024)
            while (true) {
                val count = it.read(buffer)
                if (count < 0) break
                out.write(buffer, 0, count)
                if (out.size() > limit) throw StatementProblem.tooLarge(out.size().toLong())
            }
        }
        return PickedFile(shown.orEmpty(), out.toByteArray())
    } catch (_: IOException) {
        throw StatementProblem(StatementProblem.UNREADABLE)
    } catch (_: RuntimeException) { // whatever the other app's provider throws, such as a SecurityException
        throw StatementProblem(StatementProblem.UNREADABLE)
    } catch (_: OutOfMemoryError) {
        throw StatementProblem(StatementProblem.UNREADABLE)
    }
}
