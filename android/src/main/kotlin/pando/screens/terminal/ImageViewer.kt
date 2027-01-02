package pando.screens.terminal

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.geometry.center
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import pando.data.Picture

/** A [picture] over the whole phone: two fingers or a double tap bring it closer, a tap or back puts it away. */
@Composable
fun ImageViewer(picture: Picture, onClose: () -> Unit) {
	val bitmap by produceState<ImageBitmap?>(null, picture) {
		value = withContext(Dispatchers.Default) { picture.bitmap()?.asImageBitmap() } ?: value
	}

	Dialog(
		onDismissRequest = onClose,
		properties = DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false),
	) {
		BoxWithConstraints(
			Modifier
				.fillMaxSize()
				.background(Color.Black),
		) {
			val image = bitmap ?: return@BoxWithConstraints
			val room = Size(constraints.maxWidth.toFloat(), constraints.maxHeight.toFloat())
			val size = Size(image.width.toFloat(), image.height.toFloat())
			val zoom = remember(room, size) { Zoom(room, size) }

			Image(
				bitmap = image,
				contentDescription = "Image",
				modifier = Modifier
					.fillMaxSize()
					.pointerInput(zoom) {
						detectTransformGestures { at, pan, by, _ -> zoom.move(at, pan, by) }
					}
					.pointerInput(zoom) {
						detectTapGestures(onDoubleTap = zoom::turn, onTap = { onClose() })
					}
					.graphicsLayer {
						scaleX = zoom.scale
						scaleY = zoom.scale
						translationX = zoom.shift.x
						translationY = zoom.shift.y
					},
			)
		}
	}
}

/** How close an image of [size] is seen in a [room]: [scale] times as large as it just fits, its middle a [shift] off that of the room. */
class Zoom(private val room: Size, size: Size) {
	private val fit = minOf(room.width / size.width, room.height / size.height)
	private val whole = size * fit

	var scale by mutableFloatStateOf(1f)
		private set
	var shift by mutableStateOf(Offset.Zero)
		private set

	/** Moves it by [pan] and brings it so many times closer [by] what is under [at], with no edge of the room free that it can fill. */
	fun move(at: Offset, pan: Offset, by: Float) {
		val next = (scale * by).coerceIn(1f, maxOf(4f, 4 / fit))
		val middle = at - room.center
		val moved = middle + pan - (middle - shift) * (next / scale)
		val x = maxOf(0f, (whole.width * next - room.width) / 2)
		val y = maxOf(0f, (whole.height * next - room.height) / 2)

		scale = next
		shift = Offset(moved.x.coerceIn(-x, x), moved.y.coerceIn(-y, y))
	}

	/** Brings it close at [at], its pixels at least those of the phone, and back. */
	fun turn(at: Offset) = move(at, Offset.Zero, if (scale > 1) 1 / scale else maxOf(2.5f, 1 / fit))
}
