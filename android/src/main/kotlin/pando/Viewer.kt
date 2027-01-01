package pando

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.geometry.center
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.clipRect
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlin.math.roundToInt

/** An image as it is drawn on the screen: [bitmap] over so many [cells]. */
class Drawn(val cells: IntSize, val bitmap: ImageBitmap)

/** The images a [screen] shows, out of its [pictures], decoded as they come into sight for cells of the size [cell]. */
@Composable
fun drawnOf(screen: Screen, pictures: Map<Int, Picture>, cell: Size): Map<Int, Drawn> {
	val drawn = remember { mutableStateMapOf<Int, Drawn>() }
	val shown = remember(screen) { screen.strips.flatten().map(Strip::id).distinct() }

	for (id in shown) {
		key(id) {
			val picture = pictures[id]

			LaunchedEffect(picture, cell) {
				val cells = picture?.cells ?: IntSize.Zero
				val most = cells.width * cells.height * cell.width * cell.height
				val bitmap = withContext(Dispatchers.Default) { picture?.bitmap(most.toInt()) }

				if (bitmap == null) {
					drawn -= id
				} else {
					drawn[id] = Drawn(cells, bitmap.asImageBitmap())
				}
			}

			DisposableEffect(Unit) {
				onDispose { drawn -= id }
			}
		}
	}

	return drawn
}

/** Draws the [strips] of a line of the screen, whose cells have the size [cell]. */
fun Modifier.drawing(strips: List<Strip>, drawn: Map<Int, Drawn>, cell: Size): Modifier {
	if (strips.isEmpty()) {
		return this
	}

	return drawBehind {
		for (strip in strips) {
			drawn[strip.id]?.let { draw(strip, it, cell) }
		}
	}
}

/** Draws all of an image where its first cell would be, in the middle of its cells as in kitty, and cuts it to the [strip]. */
private fun DrawScope.draw(strip: Strip, image: Drawn, cell: Size) {
	val room = Size(image.cells.width * cell.width, image.cells.height * cell.height)
	val bitmap = image.bitmap
	val scale = minOf(room.width / bitmap.width, room.height / bitmap.height)
	val size = IntSize((bitmap.width * scale).roundToInt(), (bitmap.height * scale).roundToInt())
	val left = (strip.at - strip.from) * cell.width + (room.width - size.width) / 2
	val top = -strip.row * cell.height + (room.height - size.height) / 2

	clipRect(left = strip.at * cell.width, right = (strip.at + strip.columns) * cell.width, bottom = cell.height) {
		drawImage(bitmap, dstOffset = IntOffset(left.roundToInt(), top.roundToInt()), dstSize = size)
	}
}

/** A [picture] over the whole phone: two fingers or a double tap bring it closer, a tap or back puts it away. */
@Composable
fun Viewer(picture: Picture, onClose: () -> Unit) {
	val bitmap by produceState<ImageBitmap?>(null, picture) {
		value = withContext(Dispatchers.Default) { picture.bitmap(PIXELS)?.asImageBitmap() } ?: value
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
