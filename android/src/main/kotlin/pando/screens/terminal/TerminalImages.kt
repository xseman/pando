package pando.screens.terminal

import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.clipRect
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import pando.data.Frame
import pando.data.Picture
import pando.data.Strip
import kotlin.math.roundToInt

/** An image as it is drawn on the screen: [bitmap] over so many [cells]. */
class Drawn(val cells: IntSize, val bitmap: ImageBitmap)

/** The images a [frame] shows, out of its [pictures], decoded as they come into sight for cells of the size [cell]. */
@Composable
fun drawnOf(frame: Frame, pictures: Map<Int, Picture>, cell: Size): Map<Int, Drawn> {
	val drawn = remember { mutableStateMapOf<Int, Drawn>() }
	val shown = remember(frame) { frame.strips.flatten().map(Strip::id).distinct() }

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
