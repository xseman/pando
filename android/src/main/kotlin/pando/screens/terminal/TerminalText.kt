package pando.screens.terminal

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.takeOrElse
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.LinkAnnotation
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.withStyle
import pando.data.ESCAPE
import pando.data.each

/** The colors of a terminal: its text, its background and the 16 a program names by number. */
class Palette(
	val ink: Color,
	val paper: Color,
	private val named: List<Color>,
) {
	/** Color [n] of the 256: the named ones, a cube of 6 by 6 by 6, then grays. */
	fun color(n: Int): Color {
		if (n < 16) {
			return named[n]
		}

		if (n >= 232) {
			val gray = 8 + 10 * (n - 232)

			return Color(gray, gray, gray)
		}

		val cube = n - 16

		return Color(level(cube / 36), level(cube / 6 % 6), level(cube % 6))
	}

	private fun level(step: Int) = if (step == 0) 0 else 55 + 40 * step
}

/** How the text after an escape looks. */
private data class Pen(
	val ink: Color = Color.Unspecified,
	val paper: Color = Color.Unspecified,
	val bold: Boolean = false,
	val faint: Boolean = false,
	val italic: Boolean = false,
	val underline: Boolean = false,
	val strike: Boolean = false,
	val inverse: Boolean = false,
)

private const val HYPERLINK = "\u001b]8;"

/** An address in plain text, without the marks that end its sentence (termlink.go in internal/ui). */
private val ADDRESS = Regex("https?://[^\\s<>\"'`]*[^\\s<>\"'`.,;:!?)]")

/**
 * The text of a line the daemon drew on a screen of so many [columns], in its colors and styles, its links to the web ones to tap: a
 * file is on the machine, not on the phone.
 */
fun styled(line: String, columns: Int, palette: Palette): AnnotatedString = buildAnnotatedString {
	var pen = Pen()
	var link = ""
	var start = 0

	fun write(end: Int) {
		val from = length

		withStyle(pen.style(palette)) {
			append(line, start, end)
		}

		if (link.isNotEmpty()) {
			addLink(LinkAnnotation.Url(link), from, length)
		}
	}

	ESCAPE.each(line) { escape ->
		write(escape.start())
		start = escape.end()

		val parameters = escape.group(1)
		if (parameters != null) {
			pen = pen.after(parameters, palette)
		} else {
			link = escape.group(2).orEmpty().takeIf { it.startsWith("http") }.orEmpty()
		}
	}

	write(line.length)

	if ("://" in line && HYPERLINK !in line) {
		val text = toAnnotatedString().text

		for (address in ADDRESS.findAll(text)) {
			val end = address.range.last + 1

			if (end < text.length || end < columns - 4) { // ponytail: one cut at the edge goes on below, and half of it leads elsewhere
				addLink(LinkAnnotation.Url(address.value), address.range.first, end)
			}
		}
	}
}

private fun Pen.style(palette: Palette): SpanStyle {
	val front = if (inverse) paper.takeOrElse { palette.paper } else ink.takeOrElse { palette.ink }
	val back = if (inverse) ink.takeOrElse { palette.ink } else paper
	val lines = listOfNotNull(
		TextDecoration.Underline.takeIf { underline },
		TextDecoration.LineThrough.takeIf { strike },
	)

	return SpanStyle(
		color = if (faint) front.copy(alpha = 0.6f) else front,
		background = back,
		fontWeight = if (bold) FontWeight.Bold else null,
		fontStyle = if (italic) FontStyle.Italic else null,
		textDecoration = TextDecoration.combine(lines),
	)
}

/** The pen after an SGR sequence with [parameters]. */
private fun Pen.after(parameters: String, palette: Palette): Pen {
	val codes = ArrayDeque(parameters.split(';'))
	var pen = this

	while (codes.isNotEmpty()) {
		val code = codes.removeFirst()

		pen = when (code) {
			"", "0" -> Pen()
			"1" -> pen.copy(bold = true)
			"2" -> pen.copy(faint = true)
			"3" -> pen.copy(italic = true)
			"7" -> pen.copy(inverse = true)
			"9" -> pen.copy(strike = true)
			"22" -> pen.copy(bold = false, faint = false)
			"23" -> pen.copy(italic = false)
			"24", "4:0" -> pen.copy(underline = false)
			"27" -> pen.copy(inverse = false)
			"29" -> pen.copy(strike = false)
			"38" -> pen.copy(ink = codes.color(palette))
			"39" -> pen.copy(ink = Color.Unspecified)
			"48" -> pen.copy(paper = codes.color(palette))
			"49" -> pen.copy(paper = Color.Unspecified)
			"58" -> pen.also { codes.color(palette) } // the color of an underline, drawn in the text's
			else -> pen.named(code, palette)
		}
	}

	return pen
}

private fun Pen.named(code: String, palette: Palette): Pen {
	if (code.startsWith("4") && code.length != 2) { // 4, and 4:3 for a curly one
		return copy(underline = true)
	}

	return when (val n = code.toIntOrNull()) {
		in 30..37 -> copy(ink = palette.color(n!! - 30))
		in 40..47 -> copy(paper = palette.color(n!! - 40))
		in 90..97 -> copy(ink = palette.color(n!! - 82))
		in 100..107 -> copy(paper = palette.color(n!! - 92))
		else -> this
	}
}

/** Takes the rest of a color off the codes: 5 and its number, or 2 and its red, green and blue. */
private fun ArrayDeque<String>.color(palette: Palette): Color {
	fun next() = removeFirstOrNull()?.toIntOrNull() ?: 0

	return when (next()) {
		5 -> palette.color(next())
		2 -> Color(next(), next(), next())
		else -> Color.Unspecified
	}
}

/** The named colors on a light and on a dark background, as VS Code has them. */
val LIGHT = colors("000000 cd3131 107c10 949800 0451a5 bc05bc 0598bc 555555 666666 cd3131 14ce14 b5ba00 0451a5 bc05bc 0598bc a5a5a5")
val DARK = colors("000000 cd3131 0dbc79 e5e510 2472c8 bc3fbc 11a8cd e5e5e5 666666 f14c4c 23d18b f5f543 3b8eea d670d6 29b8db e5e5e5")

private fun colors(hex: String) = hex.split(' ').map { Color(0xff000000 or it.toLong(16)) }
