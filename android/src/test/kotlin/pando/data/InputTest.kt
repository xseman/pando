package pando.data

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class InputTest {
	private fun typed(text: String, deleted: Int = 0) = Input.Text(backspace(deleted) + text)

	private fun left(times: Int) = Input.Key(LEFT, times = times)

	private fun right(times: Int) = Input.Key(RIGHT, times = times)

	/** What makes [to] of [from], the cursor at the | of each. */
	private fun edit(from: String, to: String): List<Input> {
		fun field(text: String) = Field(text.replace("|", ""), text.indexOf('|'))

		return edit(field(from), field(to))
	}

	@Test
	fun `types letters and corrects their word`() {
		assertEquals(listOf(typed("h")), edit("te|", "teh|"))
		assertEquals(listOf(typed("he ", deleted = 2)), edit("teh|", "the |"))
		assertEquals(listOf(typed("", deleted = 4)), edit("one two|", "one|"))
	}

	@Test
	fun `goes to the word it changes and back`() {
		assertEquals(listOf(left(3)), edit("one two|", "one |two"))
		assertEquals(listOf(left(4), typed("s")), edit("one two|", "ones| two"))
		assertEquals(listOf(typed("six", deleted = 3), right(4)), edit("one| two", "six two|"))
		assertEquals(listOf(right(2), typed("", deleted = 3)), edit("one t|wo", "one |"))
	}

	@Test
	fun `changes the letter at the cursor among others like it`() {
		assertEquals(listOf(typed("a")), edit("aa|aa", "aaa|aa"))
		assertEquals(listOf(typed("", deleted = 1)), edit("aa|aa", "a|aa"))
	}

	@Test
	fun `takes an emoji of several code points for one character, as agents do`() {
		val dark = "👍🏿"
		val light = "👍🏻"
		val family = "👨‍👩‍👧"

		assertEquals(listOf(typed("", deleted = 1)), edit("a$dark|", "a|"))
		assertEquals(listOf(typed(light, deleted = 1)), edit("a$dark|", "a$light|"))
		assertEquals(listOf(left(2)), edit("a$family!|", "a|$family!"))
	}

	@Test
	fun `joins text and repeated keys, but no enter`() {
		val up = Input.Key(UP)
		val enter = Input.Key(ENTER)

		assertEquals(Input.Text("ab"), Input.Text("a").and(Input.Text("b")))
		assertEquals(Input.Key(UP, times = 3), Input.Key(UP, times = 2).and(up))
		assertNull(up.and(Input.Key(DOWN)))
		assertNull(Input.Text("a").and(enter))
		assertNull(enter.and(enter))
	}
}
