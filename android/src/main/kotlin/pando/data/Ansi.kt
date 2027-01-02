package pando.data

import java.util.regex.Matcher

/** The escapes the daemon draws a line with: SGR with its parameters, and OSC 8 with the address of a link. */
val ESCAPE = Regex("\u001b\\[([0-9;:]*)m|\u001b]8;[^;]*;([^\u0007\u001b]*)(?:\u0007|\u001b\\\\)")

/** What a line has before the text to edit: what a shell or an agent waits behind, or an agent's label of a paste or a picture. */
private val AHEAD = Regex("^(.*\\[(Paste|Image)[^\\]]*]|.*?[$#%>❯›!][ \u00a0])")

/** A character as terminals and agents count them: an emoji of several code points is one. */
private val CHARACTER = Regex("\\X")

/** What may be a part of one: nothing of Latin, and none of the lines and marks agents draw. */
private val PART = Regex("[^ -\u02ff\u2010-\u20cf\u2100-\u2bff]")

/** One of two columns. */
private val WIDE = Regex("[\\p{IsEmoji_Presentation}\\p{IsHan}\\p{IsHiragana}\\p{IsKatakana}\\p{IsHangul}\ufe0f]")

fun charactersOf(text: CharSequence): List<String> {
	if (PART !in text) {
		return text.map(Char::toString) // as most is, and CHARACTER takes a phone several µs for each
	}

	return buildList {
		CHARACTER.each(text) { add(it.group()) }
	}
}

/** Finds each match in [text] by one matcher: findAll sets up another for each, which was a fifth of what a phone did for a screen. */
inline fun Regex.each(text: CharSequence, onMatch: (Matcher) -> Unit) {
	val matcher = toPattern().matcher(text)

	while (matcher.find()) {
		onMatch(matcher)
	}
}

/** The columns of a terminal [text] takes. */
fun columnsOf(text: CharSequence): Int = charactersOf(text).sumOf { if (WIDE in it) 2L else 1L }.toInt()

/** Where the [column] of a terminal is in [text], past its end too. */
fun offsetOf(text: CharSequence, column: Int): Int {
	val characters = charactersOf(text)
	val columns = if (WIDE in text) characters.flatMap { if (WIDE in it) listOf(it, "") else listOf(it) } else characters

	return columns.take(column).sumOf { it.length } + maxOf(0, column - columns.size)
}

/** What a [line] the daemon drew has to edit at the [column]: the text before it, and the rest of a word it is in. More may be a hint. */
fun field(line: String, column: Int): Field {
	val row = line.replace(ESCAPE, "")
	val at = offsetOf(row, column)
	val before = row.padEnd(at).take(at).replace(AHEAD, "").trimStart()
	val inWord = before.takeLast(1).any(Char::isLetterOrDigit)
	val rest = if (inWord) row.drop(at).takeWhile(Char::isLetterOrDigit) else ""

	return Field(before + rest, before.length)
}
