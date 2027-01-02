package pando.screens.terminal

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.LinkAnnotation
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.font.FontWeight
import pando.data.charactersOf
import pando.data.field
import kotlin.test.Test
import kotlin.test.assertEquals

private const val COLUMNS = 55

class TerminalTextTest {
	private val palette = Palette(ink = Color.Black, paper = Color.White, named = LIGHT)

	/** The style of [text] in [line], as the daemon sends it. */
	private fun styleOf(text: String, line: String): SpanStyle {
		val drawn = styled(line, COLUMNS, palette)
		val at = drawn.text.indexOf(text)

		return drawn.spanStyles.first { at in it.start..<it.end }.item
	}

	@Test
	fun `colors by name, by number and by value`() {
		val line = "\u001b[31mnamed\u001b[0m \u001b[38;5;208mnumber\u001b[m \u001b[38;2;1;2;3;48;2;4;5;6mvalue"

		assertEquals(LIGHT[1], styleOf("named", line).color)
		assertEquals(Color(255, 135, 0), styleOf("number", line).color)
		assertEquals(Color(1, 2, 3), styleOf("value", line).color)
		assertEquals(Color(4, 5, 6), styleOf("value", line).background)
		assertEquals("named number value", styled(line, COLUMNS, palette).text)
	}

	@Test
	fun `a style ends where it is turned off`() {
		val line = "\u001b[1mbold\u001b[22m plain \u001b[7mturned\u001b[27m"

		assertEquals(FontWeight.Bold, styleOf("bold", line).fontWeight)
		assertEquals(null, styleOf("plain", line).fontWeight)
		assertEquals(Color.White, styleOf("turned", line).color)
		assertEquals(Color.Black, styleOf("turned", line).background)
	}

	@Test
	fun `a link is one to tap, its address not shown`() {
		val drawn = styled("see \u001b]8;;https://example.com\u0007the page\u001b]8;;\u0007.", COLUMNS, palette)
		val link = drawn.getLinkAnnotations(0, drawn.length).single()

		assertEquals("see the page.", drawn.text)
		assertEquals("the page", drawn.text.substring(link.start, link.end))
		assertEquals("https://example.com", (link.item as LinkAnnotation.Url).url)
	}

	@Test
	fun `a link to a file is plain text, as opening it crashes the app`() {
		val drawn = styled("see \u001b]8;;file:///etc/hosts\u0007hosts\u001b]8;;\u0007.", COLUMNS, palette)

		assertEquals("see hosts.", drawn.text)
		assertEquals(emptyList(), drawn.getLinkAnnotations(0, drawn.length))
	}

	@Test
	fun `an address in plain text is a link, but not half of one the edge cuts`() {
		fun links(line: String): List<String> {
			val drawn = styled(line, COLUMNS, palette)

			return drawn.getLinkAnnotations(0, drawn.length).map { (it.item as LinkAnnotation.Url).url }
		}

		val long = "https://example.com/" + "a".repeat(33)

		assertEquals(listOf("https://example.com/a?b=1"), links("Opened (https://example.com/a?b=1)."))
		assertEquals(listOf("https://example.com/"), links("\u001b[34mhttps://example.com/\u001b[m"))
		assertEquals(listOf(long), links("$long, and"))
		assertEquals(emptyList(), links(long))
	}

	@Test
	fun `a character is what a terminal counts as one`() {
		val characters = listOf("a", "ž", "│", "❯", "⠿", "e\u0301", "✔\ufe0f", "👍🏿", "👨\u200d👩\u200d👧", "\r\n")

		assertEquals(characters.map { listOf(it) }, characters.map { charactersOf(it) })
		assertEquals(characters, charactersOf(characters.joinToString("")))
	}

	@Test
	fun `what there is to edit at the cursor`() {
		fun edited(line: String, x: Int) = field(line, x).run { text.take(at) + "|" + text.drop(at) }

		assertEquals("fix the |", edited("\u001b[1m❯\u00a0\u001b[mfix the\u001b[2m tests", 10))
		assertEquals("fix the te|sts", edited("› fix the tests now", 12))
		assertEquals("raise it to 100% |", edited("~/shop$ raise it to 100%", 25))
		assertEquals("|", edited("> [Pasted text #1 +39 lines]", 28))
		assertEquals("✅ 👍🏿 done|", edited("› ✅ 👍🏿 done", 12))
	}
}
