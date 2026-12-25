package com.productexit.app.feature.account

import android.graphics.RectF
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.net.ApiException
import com.productexit.app.feature.common.userMessage
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** Which square of a photo to keep. */
data class PhotoCrop(
    /** 1 shows the whole of the photo's shorter side. */
    val zoom: Double = 1.0,
    /** How far the photo is moved, in widths of the square. */
    val x: Double = 0.0,
    val y: Double = 0.0,
) {
    data class Square(val left: Double, val top: Double, val side: Double)

    /** Kept so that the photo fills the square. */
    fun clamped(width: Int, height: Int): PhotoCrop {
        val zoom = zoom.coerceIn(1.0, MAX_ZOOM)
        val shorter = minOf(width, height).toDouble()
        val maxX = ((width / shorter * zoom - 1) / 2).coerceAtLeast(0.0)
        val maxY = ((height / shorter * zoom - 1) / 2).coerceAtLeast(0.0)
        return PhotoCrop(zoom, x.coerceIn(-maxX, maxX), y.coerceIn(-maxY, maxY))
    }

    /** The square, in the photo's pixels from its top left. */
    fun square(width: Int, height: Int): Square {
        val crop = clamped(width, height)
        val side = minOf(width, height) / crop.zoom
        return Square((width - side) / 2 - crop.x * side, (height - side) / 2 - crop.y * side, side)
    }

    companion object {
        const val MAX_ZOOM = 4.0
    }
}

data class PhotoState(
    /** The photo to crop. */
    val photo: BitmapPicture? = null,
    val crop: PhotoCrop = PhotoCrop(),
    val opening: Boolean = false,
    val busy: Boolean = false,
    val notice: String? = null,
    val saved: Boolean = false,
)

/** Opens a photo, crops it and makes it the person's own. */
class ProfilePhotoViewModel(private val account: AccountApi) : ViewModel() {
    var state by mutableStateOf(PhotoState())
        private set

    fun open(read: () -> PickedFile) {
        if (state.opening || state.busy) return
        state = PhotoState(opening = true)
        viewModelScope.launch {
            val photo = withContext(Dispatchers.IO) {
                try {
                    AndroidPictures.decode(read().bytes, MAX_PIXELS)
                } catch (_: StatementProblem) {
                    null
                }
            }
            state = PhotoState(photo = photo, notice = if (photo == null) UNREADABLE else null)
        }
    }

    /** Moves or zooms, as far as the photo reaches. */
    fun adjust(change: PhotoCrop.() -> PhotoCrop) {
        val photo = state.photo?.bitmap ?: return
        if (!state.busy) state = state.copy(crop = state.crop.change().clamped(photo.width, photo.height))
    }

    fun discard() {
        if (!state.busy) state = PhotoState()
    }

    fun save() {
        val photo = state.photo ?: return
        if (state.busy) return
        state = state.copy(busy = true, notice = null)
        viewModelScope.launch {
            val jpeg = withContext(Dispatchers.Default) { jpeg(photo, state.crop) }
            state = if (jpeg == null) {
                state.copy(busy = false, notice = UNREADABLE)
            } else {
                try {
                    account.savePhoto(jpeg)
                    account.refreshUser()
                    PhotoState(saved = true)
                } catch (e: ApiException) {
                    // Sending the same photo again does no harm.
                    state.copy(busy = false, notice = e.userMessage())
                }
            }
        }
    }

    private fun jpeg(photo: BitmapPicture, crop: PhotoCrop): ByteArray? {
        val from = crop.square(photo.bitmap.width, photo.bitmap.height)
        val side = from.side.toInt().coerceIn(1, 1024)
        val square = RectF(from.left.toFloat(), from.top.toFloat(), (from.left + from.side).toFloat(), (from.top + from.side).toFloat())
        return listOf(90, 75, 60, 40, 20).firstNotNullOfOrNull { quality ->
            photo.square(square, side, side, quality)?.takeIf { it.size < MAX_BYTES }
        }
    }

    private companion object {
        /** The server takes 2 MB, with what a form adds around the file. */
        const val MAX_BYTES = 2 * 1024 * 1024 - 64 * 1024
        const val MAX_PIXELS = 9_000_000L
        const val UNREADABLE = "That file isn't a photo this app can open. Choose another one."
    }
}
