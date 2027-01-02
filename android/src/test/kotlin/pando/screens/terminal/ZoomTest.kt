package pando.screens.terminal

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import kotlin.test.Test
import kotlin.test.assertEquals

class ZoomTest {
	private val room = Size(1000f, 2000f)

	@Test
	fun `keeps what is under the fingers there`() {
		val zoom = Zoom(room, size = room)

		zoom.move(at = Offset(250f, 500f), pan = Offset.Zero, by = 2f)

		assertEquals(2f, zoom.scale)
		assertEquals(Offset(250f, 500f), zoom.shift) // a quarter in from the corner stays a quarter in
	}

	@Test
	fun `leaves no edge free that the image can fill`() {
		val zoom = Zoom(room, size = Size(2000f, 1000f)) // it fits 1000 by 500

		zoom.move(at = Offset(500f, 1000f), pan = Offset(9000f, 9000f), by = 2f)

		assertEquals(Offset(500f, 0f), zoom.shift)
	}

	@Test
	fun `goes back to all of it`() {
		val zoom = Zoom(room, size = Size(4000f, 1000f))

		zoom.turn(Offset(100f, 1000f))
		assertEquals(4f, zoom.scale) // a pixel for each of its own

		zoom.turn(Offset(700f, 1000f))
		assertEquals(1f to Offset.Zero, zoom.scale to zoom.shift)
	}
}
