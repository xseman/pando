package pando.screens.terminal

import androidx.compose.ui.unit.IntSize
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class SizingTest {
	private val desk = IntSize(120, 40)
	private val phone = IntSize(55, 60)
	private val sizing = Sizing()

	@Test
	fun `gives back the size the session had before the phone's`() {
		sizing.keeps(desk, now = 100_000)
		sizing.given += phone
		sizing.keeps(phone, now = 101_000)

		assertEquals(desk, sizing.own)
	}

	@Test
	fun `knows an earlier size of the phone's from the session's own`() {
		sizing.keeps(desk, now = 100_000)
		sizing.given += phone
		sizing.given += IntSize(110, 25) // turned on its side, and the answer never came
		sizing.keeps(phone, now = 101_000)

		assertEquals(desk, sizing.own)
	}

	@Test
	fun `holds on to a session a PC nobody sits at takes every 30 s`() {
		for (now in 100_000L..190_000L step 30_000) {
			sizing.given += phone

			assertTrue(sizing.keeps(desk, now))
		}
	}

	@Test
	fun `lets go of a session somebody at a PC takes back at once`() {
		sizing.given += phone
		sizing.keeps(desk, now = 100_000)
		sizing.given += phone

		assertFalse(sizing.keeps(desk, now = 103_000))
	}
}
