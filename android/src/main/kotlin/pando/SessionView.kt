package pando

import android.os.SystemClock
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.unit.IntSize
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.conflate
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.merge
import kotlinx.coroutines.flow.onEach
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.IOException
import kotlin.math.abs

/** The lines a program scrolls for one notch of the wheel. */
const val WHEEL = 3

/** What the phone shows of session [id], and how much of its size it takes over. */
class SessionView(private val id: String, private val remote: Remote) {
	var screen by mutableStateOf<Screen?>(null)
		private set

	/** The images its programs drew, by their id. */
	var pictures by mutableStateOf<Map<Int, Picture>>(emptyMap())
		private set

	/** The change of them the phone is up to, null before it asked for any. */
	private var changes: Long? = null

	/** The pixels of a cell, by which a program sizes its images. */
	var cell = IntSize.Zero

	/** Whether the session has the size of the phone, which a PC that shows it too sees as a narrow one. */
	var fits by mutableStateOf(false)

	/** The columns and rows the phone has room for. */
	var room by mutableStateOf(IntSize.Zero)

	/** The lines scrolled back into the history, counted from [pushed] of them. */
	var back by mutableIntStateOf(0)
		private set
	private var pushed = 0

	/** The notches of the wheel the session has not heard of yet. */
	private var owed = 0

	/** What was typed and is not there yet, the first of it on its way. */
	private val typed = mutableStateListOf<Input>()

	/** How many times some of it got lost, after which nobody knows what the session has in its line. */
	var losses by mutableIntStateOf(0)
		private set

	/** What there is to edit in the session, null while something typed is on its way there. */
	val field get() = screen?.field?.takeIf { typed.isEmpty() }

	/** When the last text of it got there. */
	private var texted = 0L

	/** What it shows comes on a line of its own, where waiting for it holds up nothing. */
	private val watching = Line(remote.daemon)
	private val typing = Line(remote.daemon, silence = 60_000) // or one typed on while the session was left stays open

	private val session get() = remote.sessions?.find { it.id == id }

	/** Brings what the session draws until cancelled, and gives it back the size it had. */
	suspend fun follow() {
		val sizing = Sizing()
		val drawn = remote.drawn.filter { it == null || it == id && screen?.version == 0L }
		val asked = snapshotFlow { listOf(back, fits, room, session?.state, session?.asleep) }

		val stale = merge(drawn, asked).onEach {
			if (it == null) { // the machine is back, and hears nothing on the lines from before
				watching.close()
				typing.close()
			}
		}

		try {
			stale.conflate().collectLatest {
				do {
					try {
						var shown = bring(sizing)

						if (changes == null) {
							shown = bring(sizing) // with its images, for which the text would have waited
						}

						while (shown.version != 0L) {
							shown = bring(sizing, fetch(after = shown.version))
						}
					} catch (_: IOException) {
						// Remote says why.
					}

					delay(1_000) // ponytail: this late comes what draws on a host with a pando before v0.22, which has no versions
					snapshotFlow { remote.lost }.first { it == null }
				} while (remote.daemon.keeps && session?.asleep == false && session?.state != State.EXITED)
			}
		} finally {
			watching.close() // or what it draws next counts as seen
			typing.close()

			if (sizing.given.isNotEmpty()) {
				val size = sized(sizing.own, screen)

				remote.ask { daemon -> // ponytail: once, as the PC that shows it next gives it its own size anyway
					try {
						daemon.call("session.screen", json("id" to id, "cols" to size.width, "rows" to size.height))
					} catch (_: Refused) {
						// It was killed.
					}
				}
			}
		}
	}

	/** Shows the session as it is now, or as it came in [seen], in the size it is to have. */
	private suspend fun bring(sizing: Sizing, seen: Screen? = null): Screen = withContext(NonCancellable) {
		var next = seen ?: fetch()
		fits = sizing.keeps(next.size, System.currentTimeMillis()) && fits

		if (fits && session?.asleep != true) { // until it wakes it has the few rows of its notice, none of its own
			val size = sized(room, next)

			if (next.size != size) {
				sizing.given += size
				next = fetch(size)
			}
		} else if (next.size != sizing.own) {
			next = fetch(sized(sizing.own, next))
			sizing.given.clear()
		}

		if (next.history == 0) {
			back = 0
		}

		screen = next
		next
	}

	/** The [size] to give the session that shows [screen]. A shell gets no fewer rows: it would lose its last ones, as it draws none anew. */
	private fun sized(size: IntSize, screen: Screen?): IntSize {
		if (session?.shell != true || screen == null || screen.scrollsItself) {
			return size
		}

		return IntSize(size.width, maxOf(size.height, screen.size.height)) // ponytail: until cvt 1.1.0, which moves them to the history
	}

	/** Asks for the screen in [size], its own for none, and only once it is another than [after]. */
	private suspend fun fetch(size: IntSize = IntSize.Zero, after: Long = 0): Screen {
		val scroll = back
		val from = pushed

		val params = json(
			"id" to id,
			"cols" to size.width,
			"rows" to size.height,
			"scroll" to scroll,
			"pushed" to from,
			"after" to after,
		)

		if (screen != null) {
			params.put("graphics", true).put("cell_width", cell.width).put("cell_height", cell.height).put("graphics_from", changes ?: 0)
		}

		val answer = watching.call("session.screen", params, patience = if (after == 0L) PATIENCE else Int.MAX_VALUE.toLong())

		return withContext(Dispatchers.Default) {
			reading {
				val result = answer.getJSONObject("result")

				if (params.has("graphics")) {
					pictures = pictures.after(result.optString("graphics"))
					changes = result.optLong("graphics_next")
				}

				Screen(result, scroll, from)
			}
		}
	}

	/** Types [input] after all that was before it, waking the session when it sleeps. */
	fun type(input: Input) {
		live()

		val waits = if (typed.size > 1) typed.last().and(input) else null

		if (waits != null) {
			typed[typed.lastIndex] = waits
		} else {
			typed += input
		}

		if (typed.size > 1) {
			return // those before it take it along
		}

		remote.ask {
			try {
				while (typed.isNotEmpty()) {
					give(typed.first())
					typed.removeAt(0)
				}
			} finally {
				if (typed.isNotEmpty()) {
					typed.clear() // without the part that got lost the rest would say something else
					losses++
				}
			}
		}
	}

	private suspend fun give(input: Input) {
		if (input == Input.Key(ENTER)) {
			delay(texted + 150 - SystemClock.uptimeMillis()) // codex takes one within 120 ms of text for a newline of it
		}

		val waking = session?.asleep == true

		typing.call("session.input", input.fields().put("id", id).put("wake", true), patience = if (waking) WAKING else PATIENCE)

		if (input is Input.Text) {
			texted = SystemClock.uptimeMillis()
		}
	}

	/** Scrolls [steps] up, down for less than 0, by what scrolls the session: its history here, or its program (term.wheel in internal/ui). */
	fun scroll(steps: Int) {
		val shown = screen ?: return

		if (!shown.scrollsItself) {
			val now = if (back == 0) 0 else back + shown.pushed - pushed

			back = (now + steps).coerceIn(0, shown.history)
			pushed = shown.pushed

			return
		}

		owed += steps

		if (owed != steps) {
			return // the request before it, still waiting, takes these too
		}

		remote.ask {
			val notches = owed
			owed = 0

			if (shown.mouse) {
				val wheel = Input.Mouse("wheel", if (notches > 0) 4 else 5, shown.size.width / 2, shown.size.height / 2)

				coroutineScope {
					repeat(abs(notches)) { // all at once: they are the same, and each would wait for the one before it
						launch { typing.call("session.input", wheel.fields().put("id", id)) }
					}
				}
			} else {
				val arrows = Input.Key(if (notches > 0) UP else DOWN, times = abs(notches) * WHEEL)

				typing.call("session.input", arrows.fields().put("id", id))
			}
		}
	}

	/** Back from the history to where typing goes. */
	fun live() {
		back = 0
	}
}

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
