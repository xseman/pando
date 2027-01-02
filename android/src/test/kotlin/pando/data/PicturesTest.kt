package pando.data

import androidx.compose.ui.unit.IntSize
import kotlin.test.Test
import kotlin.test.assertEquals

class PicturesTest {
	@Test
	fun `puts an image together from its chunks`() {
		val pictures = emptyMap<Int, Picture>().after("\u001b_Ga=T,U=1,q=2,i=7,p=1,c=4,r=2,f=100,m=1;aGVs\u001b\\\u001b_Gm=0;bG8=\u001b\\")

		assertEquals(setOf(7), pictures.keys)
		assertEquals(IntSize(4, 2), pictures.getValue(7).cells)
		assertEquals("hello", String(pictures.getValue(7).data))
	}

	@Test
	fun `follows what becomes of it`() {
		val two = emptyMap<Int, Picture>().after(image(id = 7, "one") + image(id = 8, "two"))

		val resized = two.after("\u001b_Ga=p,U=1,q=2,i=7,p=1,c=8,r=4\u001b\\\u001b_Ga=p,U=1,q=2,i=9,p=1,c=8,r=4\u001b\\")
		val changed = resized.after(image(id = 8, "other") + "\u001b_Ga=d,d=I,i=7,q=2\u001b\\")

		assertEquals(IntSize(8, 4) to "one", resized.getValue(7).let { it.cells to String(it.data) })
		assertEquals(mapOf(8 to "other"), changed.mapValues { String(it.value.data) })
		assertEquals(changed, changed.after(""))
	}

	@Test
	fun `goes on after an image that came broken`() {
		val pictures = emptyMap<Int, Picture>().after("\u001b_Ga=T,U=1,q=2,i=7,p=1,c=4,r=2,f=100,m=0;aGVsb\u001b\\" + image(id = 8, "two"))

		assertEquals(mapOf(7 to "", 8 to "two"), pictures.mapValues { String(it.value.data) })
	}

	@Test
	fun `goes on after a size that is no number here`() {
		val pictures = emptyMap<Int, Picture>().after("\u001b_Ga=T,U=1,q=2,i=7,p=1,c=3000000000,r=2,f=100,m=0;\u001b\\" + image(id = 8, "two"))

		assertEquals(listOf(IntSize(0, 2), IntSize(4, 2)), pictures.values.map { it.cells })
	}

	@Test
	fun `finds the parts of images on a line, which becomes spaces there`() {
		val line = "\u001b[1m日本\u001b[m \u001b[38;5;20m${cells(1, 2..4)}\u001b[38;5;21;48;5;236m${cells(0, 0..1)}\u001b[m end"

		assertEquals(
			listOf(
				Strip(id = (3 shl 24) + 20, row = 1, from = 2, at = 5, columns = 3),
				Strip(id = (3 shl 24) + 21, row = 0, from = 0, at = 8, columns = 2),
			),
			stripsOf(line),
		)

		assertEquals("\u001b[1m日本\u001b[m \u001b[38;5;20m   \u001b[38;5;21;48;5;236m  \u001b[m end", withoutStrips(line))
	}

	@Test
	fun `tells an image beside itself apart`() {
		val parts = stripsOf("\u001b[38;5;20m${cells(0, 0..1)}${cells(0, 0..1)}")

		assertEquals(listOf(0, 2), parts.map { it.at })
	}

	@Test
	fun `knows all of the marks, those outside the first plane too`() {
		val last = String(Character.toChars(0x1d244))

		assertEquals(296, stripsOf("\u001b[38;5;20m$PLACEHOLDER$last\u0305\u0310").single().row)
	}

	private fun image(id: Int, data: String): String {
		val payload = java.util.Base64.getEncoder().encodeToString(data.toByteArray())

		return "\u001b_Ga=T,U=1,q=2,i=$id,p=1,c=4,r=2,f=100,m=0;$payload\u001b\\"
	}

	/** The cells of a row of an image whose id has 3 for its high byte. */
	private fun cells(row: Int, columns: IntRange) = columns.joinToString("") { "$PLACEHOLDER${MARKS[row]}${MARKS[it]}${MARKS[3]}" }

	private companion object {
		const val PLACEHOLDER = "\udbfb\udeee"
		const val MARKS = "\u0305\u030d\u030e\u0310\u0312"
	}
}
