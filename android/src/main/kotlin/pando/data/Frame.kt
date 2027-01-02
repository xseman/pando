package pando.data

import androidx.compose.ui.unit.IntSize
import org.json.JSONObject

/** Where a session is scrolled to: so many lines [back] in its history, which then had [pushed] of them. */
data class Place(val back: Int = 0, val pushed: Int = 0)

/** What a session shows at a moment, as session.screen has it, at [place] of its history and without the empty rows under it. */
class Frame(json: JSONObject, place: Place) {
	val size: IntSize
	val lines: List<String>

	/** The parts of images on each line, which has spaces there. */
	val strips: List<List<Strip>>
	val cursor = if (json.optBoolean("cursor_visible")) json.optInt("cursor_y") else -1
	val cursorX = json.optInt("cursor_x")

	/** What there is to edit at its cursor, a hidden one too: claude draws one of its own there. Null in the history. */
	val field: Field?

	/** Whether its program takes the mouse. */
	val mouse = json.optBoolean("mouse")

	/** Whether its program scrolls by itself, with no history in the daemon. */
	val scrollsItself = mouse || json.optBoolean("alt_screen")

	/** The lines above it the daemon keeps, and all there ever were. */
	val history = json.optInt("scrollback")
	val pushed = json.optInt("pushed")

	/** The number of its first row among all there ever were: a row keeps its own while the text moves up. */
	val top = if (place.back == 0) pushed else place.pushed - place.back

	/** Changes as it draws, 0 when the daemon does not wait for that: the program ended, or the daemon is an old one. */
	val version = json.optLong("version")

	init {
		val drawn = json.getJSONArray("lines").strings().map { it.trimEnd(' ') } // they come as wide as the screen
		val last = maxOf(cursor, drawn.indexOfLast { it.isNotBlank() })
		val shown = drawn.take(last + 1)

		size = IntSize(json.optInt("cols"), drawn.size)
		lines = shown.map(::withoutStrips)
		strips = shown.map(::stripsOf)
		field = if (place.back == 0) field(lines.getOrElse(json.optInt("cursor_y")) { "" }, cursorX) else null
	}
}
