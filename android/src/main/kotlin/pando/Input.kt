package pando

import org.json.JSONArray
import org.json.JSONObject
import kotlin.math.abs

/** The keys a program hears of by number, as the daemon has them (internal/proto/keys.go). */
const val TAB = 0x09
const val ENTER = 0x0d
const val ESC = 0x1b
const val UP = 0x110001
const val DOWN = 0x110002
const val RIGHT = 0x110003
const val LEFT = 0x110004
const val DELETE = 0x110008
const val PAGE_UP = 0x11000a
const val PAGE_DOWN = 0x11000b
const val HOME = 0x11000c
const val END = 0x11000d

/** What is held while a key is pressed. */
const val SHIFT = 1
const val ALT = 2
const val CTRL = 4

/** What a session is given. */
sealed interface Input {
	/** Text as it is typed. */
	data class Text(val text: String) : Input

	/** A key, encoded by the daemon for the mode the program is in. */
	data class Key(
		val code: Int,
		val mod: Int = 0,
		val times: Int = 1,
	) : Input

	/** Text from elsewhere, whose newlines are no enters. */
	data class Paste(val text: String) : Input

	/** What a mouse does in column [x] of row [y], for a program that takes it. */
	data class Mouse(
		val kind: String,
		val button: Int,
		val x: Int,
		val y: Int,
	) : Input
}

/** The two in one, null when the session has to hear them apart: an enter that comes with the text before it is a newline of it. */
fun Input.and(next: Input): Input? = when {
	this is Input.Text && next is Input.Text -> Input.Text(text + next.text)
	this is Input.Key && next == copy(times = 1) && code != ENTER -> copy(times = times + 1)
	else -> null
}

/** The key with ctrl held, which makes of an enter the key for a new line in the message to an agent. */
fun Input.Key.withCtrl() = if (code == ENTER) Input.Key('j'.code, CTRL) else copy(mod = mod or CTRL)

/** What session.input calls it. */
fun Input.fields(): JSONObject = when (this) {
	is Input.Text -> json("text" to text)
	is Input.Paste -> json("paste" to text)
	is Input.Mouse -> json("mouse" to json("kind" to kind, "button" to button, "x" to x, "y" to y))

	is Input.Key -> {
		val key = json("code" to code, "mod" to mod)

		json("keys" to JSONArray(List(times) { key }))
	}
}

/** The key that deletes [count] characters before the cursor, which a program takes as text. */
fun backspace(count: Int) = "\u007f".repeat(count)

/** A line to edit, and where the cursor is in it. */
data class Field(val text: String, val at: Int)

/**
 * What makes of a program's line [from] the line [to]: the keyboard of a phone corrects words and moves about the text, a terminal has
 * keys alone.
 */
fun edit(from: Field, to: Field): List<Input> {
	val old = charactersOf(from.text)
	val new = charactersOf(to.text)
	val before = charactersOf(from.text.take(from.at)).size
	val after = charactersOf(to.text.take(to.at)).size

	if (old == new) {
		return moves(before, after)
	}

	val start = old.zip(new).takeWhile { (a, b) -> a == b }.size.coerceAtMost(minOf(before, after))
	val end = old.drop(start).asReversed().zip(new.drop(start).asReversed()).takeWhile { (a, b) -> a == b }.size
	val typed = backspace(old.size - end - start) + new.subList(start, new.size - end).joinToString("")

	return moves(before, old.size - end) + Input.Text(typed) + moves(new.size - end, after)
}

private fun moves(from: Int, to: Int): List<Input> {
	return if (from == to) emptyList() else listOf(Input.Key(if (to < from) LEFT else RIGHT, times = abs(to - from)))
}
