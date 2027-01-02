package pando.data

import android.graphics.Bitmap
import android.graphics.Color
import android.graphics.ImageDecoder
import androidx.compose.runtime.Immutable
import androidx.compose.ui.unit.IntSize
import java.io.ByteArrayOutputStream
import java.io.DataInputStream
import java.io.IOException
import java.nio.ByteBuffer
import java.util.Base64
import java.util.zip.InflaterInputStream
import kotlin.math.sqrt

/** The most pixels one is decoded to: Android draws no more than 100 MB of them. */
private const val PIXELS = 4096 * 4096

/** The longest side that every phone draws at once. */
private const val SIDE = 8192

/** An image a session shows, to fill so many [cells] of its screen: the [data] and the [keys] of the command its program drew it by. */
@Immutable
class Picture(val cells: IntSize, private val keys: Map<String, String>, val data: ByteArray) {
	fun sized(cells: IntSize) = Picture(cells, keys, data)

	/** The image itself, in no more than so many pixels when it is a PNG, null when it is broken or too large for the phone. */
	fun bitmap(most: Int = PIXELS): Bitmap? = try {
		if (keys["f"] == "100") png(minOf(most, PIXELS)) else raw()
	} catch (_: IOException) {
		null
	} catch (_: OutOfMemoryError) {
		null
	}

	private fun png(most: Int): Bitmap = ImageDecoder.decodeBitmap(ImageDecoder.createSource(ByteBuffer.wrap(data))) { decoder, image, _ ->
		val (width, height) = image.size.width to image.size.height
		val scale = minOf(1f, sqrt(most / (width.toFloat() * height)))

		decoder.setTargetSize(maxOf(1, (width * scale).toInt()), maxOf(1, (height * scale).toInt()))

		if (maxOf(width, height) * scale > SIDE) {
			decoder.allocator = ImageDecoder.ALLOCATOR_SOFTWARE // that is drawn in parts
		}
	}

	private fun raw(): Bitmap? {
		val width = number("s")
		val height = number("v")
		val depth = if (keys["f"] == "24") 3 else 4

		if (width.toLong() * height !in 1..PIXELS) {
			return null
		}

		val pixels = ByteArray(width * height * depth)
		val sent = data.inputStream()

		DataInputStream(if (keys["o"] == "z") InflaterInputStream(sent) else sent).readFully(pixels)

		fun level(at: Int) = pixels[at].toInt() and 0xff

		val colors = IntArray(width * height) {
			val at = it * depth

			Color.argb(if (depth == 4) level(at + 3) else 0xff, level(at), level(at + 1), level(at + 2))
		}

		return Bitmap.createBitmap(colors, width, height, Bitmap.Config.ARGB_8888)
	}

	private fun number(key: String) = keys[key]?.toIntOrNull() ?: 0
}

private const val TERMINATOR = "\u001b\\"

/** These images by their id, once the daemon's [commands] of kitty's graphics protocol changed them (kittyImage.commands in internal/daemon). */
fun Map<Int, Picture>.after(commands: String): Map<Int, Picture> {
	val pictures = toMutableMap()

	for (command in commands.split("\u001b_Ga=").drop(1)) {
		val chunks = command.split("\u001b_G") // the first one has the keys of them all

		val keys = chunks[0].substringBefore(';').removeSuffix(TERMINATOR).split(',').associate {
			it.substringBefore('=') to it.substringAfter('=')
		}

		val id = keys.getValue("i").toInt()
		val cells = IntSize(keys["c"]?.toIntOrNull() ?: 0, keys["r"]?.toIntOrNull() ?: 0) // the daemon passes any number on

		when (command.first()) {
			'T' -> pictures[id] = Picture(cells, keys, dataOf(chunks))
			'p' -> pictures.computeIfPresent(id) { _, picture -> picture.sized(cells) }
			'd' -> pictures -= id
		}
	}

	return pictures
}

private fun dataOf(chunks: List<String>): ByteArray {
	val data = ByteArrayOutputStream()

	for (chunk in chunks) {
		try {
			data.write(Base64.getDecoder().decode(chunk.substringAfter(';').removeSuffix(TERMINATOR)))
		} catch (_: IllegalArgumentException) {
			return ByteArray(0) // the program sent it broken
		}
	}

	return data.toByteArray()
}

/** A part of image [id] on a line: from its own row [row] and column [from] on so many [columns] of it, the first at column [at] there. */
@Immutable
data class Strip(val id: Int, val row: Int, val from: Int, val at: Int, val columns: Int) {
	operator fun contains(column: Int) = column in at..<at + columns
}

/** Where an image shows a line has a character of no font for each cell, marked with its row, its column and the high byte of the id. */
private const val CELL_START = "\udbfb\udeee"
private val CELL = Regex("$CELL_START(\\p{M})(\\p{M})(\\p{M})")
private val PIECE = Regex("${ESCAPE.pattern}|${CELL.pattern}")

/** The low byte of the id, which is the color of the cell. */
private val LOW = Regex("38;5;(\\d+)")

/** The marks that stand for 0, 1, 2 and on (rowcolumn-diacritics.txt of kitty). */
private val MARKS: Map<Int, Int> = (
	"305 30d-30e 310 312 33d-33f 346 34a-34c 350-352 357 35b 363-36f 483-487 592-595 597-599 59c-5a1 5a8-5a9 5ab-5ac 5af 5c4 610-617 " +
		"657-65b 65d-65e 6d6-6dc 6df-6e2 6e4 6e7-6e8 6eb-6ec 730 732-733 735-736 73a 73d 73f-741 743 745 747 749-74a 7eb-7f1 7f3 816-819 " +
		"81b-823 825-827 829-82d 951 953-954 f82-f83 f86-f87 135d-135f 17dd 193a 1a17 1a75-1a7c 1b6b 1b6d-1b73 1cd0-1cd2 1cda-1cdb 1ce0 " +
		"1dc0-1dc1 1dc3-1dc9 1dcb-1dcc 1dd1-1de6 1dfe 20d0-20d1 20d4-20d7 20db-20dc 20e1 20e7 20e9 20f0 2cef-2cf1 2de0-2dff a66f " +
		"a67c-a67d a6f0-a6f1 a8e0-a8f1 aab0 aab2-aab3 aab7-aab8 aabe-aabf aac1 fe20-fe26 10a0f 10a38 1d185-1d189 1d1aa-1d1ad 1d242-1d244"
	)
	.split(' ')
	.flatMap { it.substringBefore('-').toInt(16)..it.substringAfter('-').toInt(16) }
	.withIndex()
	.associate { (number, mark) -> mark to number }

/** The parts of images on a [line] the daemon drew. */
fun stripsOf(line: String): List<Strip> {
	if (CELL_START !in line) {
		return emptyList()
	}

	val strips = mutableListOf<Strip>()
	var low = 0
	var column = 0
	var end = 0

	PIECE.each(line) { piece ->
		column += columnsOf(line.substring(end, piece.start()))
		end = piece.end()

		if (!piece.group().startsWith(CELL_START)) {
			low = LOW.find(piece.group())?.groupValues?.get(1)?.toInt() ?: low

			return@each
		}

		val (row, from, high) = List(3) { MARKS[piece.group(3 + it)!!.codePointAt(0)] ?: 0 }
		val next = Strip(high shl 24 or low, row, from, column, columns = 1)
		val last = strips.lastOrNull()

		if (last != null && next == last.copy(from = last.from + last.columns, at = last.at + last.columns, columns = 1)) {
			strips[strips.lastIndex] = last.copy(columns = last.columns + 1)
		} else {
			strips += next
		}

		column++
	}

	return strips
}

/** A [line] with a space for each cell of an image. */
fun withoutStrips(line: String): String = if (CELL_START in line) line.replace(CELL, " ") else line
