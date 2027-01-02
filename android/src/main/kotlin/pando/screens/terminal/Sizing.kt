package pando.screens.terminal

import androidx.compose.ui.unit.IntSize

/** Whose size a session has: its own, which the PCs that show it agree on, or the one the phone gave it. */
class Sizing {
	/** The size to give back. */
	var own = IntSize.Zero
		private set

	/** The sizes the phone asked for, whether or not it heard that they came. None while the session has its own. */
	val given = mutableSetOf<IntSize>()

	private var taken = 0L

	/** Whether the phone may go on giving it a size, now that it is seen with [size] at [now], in milliseconds. */
	fun keeps(size: IntSize, now: Long): Boolean {
		if (size in given) {
			return true
		}

		own = size

		if (given.isEmpty()) {
			return true
		}

		// A PC that shows the session takes it to its own size every 30 s, somebody there
		// or not (fetchScreen in internal/ui). Sooner than that, somebody works there.
		val alone = now - taken > 20_000

		given.clear()
		taken = now

		return alone
	}
}
