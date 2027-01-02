package pando.screens.terminal

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.unit.IntSize
import androidx.lifecycle.ViewModel
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.conflate
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.merge
import kotlinx.coroutines.flow.onEach
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import pando.data.DOWN
import pando.data.Frame
import pando.data.Input
import pando.data.MachineRepository
import pando.data.Place
import pando.data.SessionState
import pando.data.UP
import pando.data.and
import java.io.IOException
import kotlin.math.abs

/** The lines a program scrolls for one notch of the wheel. */
const val WHEEL = 3

/** What the phone shows of session [id], how much of its size it takes over, and what is on its way there. */
class TerminalViewModel(private val id: String, private val repository: MachineRepository) : ViewModel() {
	private val source = repository.session(id)

	/** What the session shows, null until it came. */
	var frame by mutableStateOf<Frame?>(null)
		private set

	/** The images in it, by their id. */
	val pictures get() = source.pictures

	/** Whether the session has the size of the phone, which a PC that shows it too sees as a narrow one. */
	var fits by mutableStateOf(false)

	/** The columns and rows the phone has room for. */
	private var room by mutableStateOf(IntSize.Zero)

	/** Where in its history it is. */
	private var place by mutableStateOf(Place())

	/** Whether that is above its end. */
	val scrolled get() = place.back > 0

	/** The notches of the wheel the session has not heard of yet. */
	private var owed = 0

	/** What was typed and is not there yet, the first of it on its way. */
	private val typed = mutableStateListOf<Input>()

	/** How many times some of it got lost, after which nobody knows what the session has in its line. */
	var losses by mutableIntStateOf(0)
		private set

	/** What there is to edit in the session, null while something typed is on its way there. */
	val field get() = frame?.field?.takeIf { typed.isEmpty() }

	val host get() = repository.host
	val lost get() = repository.lost

	private val session get() = repository.machine?.sessions?.find { it.id == id }

	/** Brings what the session draws until cancelled, and gives it back the size it had. */
	suspend fun follow() = coroutineScope {
		val sizing = Sizing()
		val drawn = repository.drawn.filter { it == null || (it == id && (frame?.version ?: 0L) == 0L) }
		val asked = snapshotFlow { listOf(place, fits, room, session?.state, session?.asleep, source.behind) }

		val seen = flow {
			while (true) {
				delay(30_000)
				emit(Unit) // or one that draws nothing counts as left: it falls asleep, and is told that nobody draws images
			}
		}

		val stale = merge(drawn, asked, seen).onEach {
			if (it == null) { // the machine is back, and hears nothing on the lines from before
				hangUp()
			}
		}

		launch {
			snapshotFlow { source.behind && frame != null && lost == null }.collectLatest { missing ->
				if (missing) {
					source.loadPictures()
				}
			}
		}

		try {
			stale.conflate().collectLatest {
				do {
					try {
						var shown = bring(sizing)

						while (shown.version != 0L) {
							shown = bring(sizing, source.frame(place, after = shown.version))
						}
					} catch (_: IOException) {
						// MachineRepository says why.
					}

					delay(1_000) // ponytail: this late comes what draws on a host with a pando before v0.22, which has no versions
					snapshotFlow { lost }.first { it == null }
				} while (source.waits && session?.asleep == false && session?.state != SessionState.EXITED)
			}
		} finally {
			hangUp() // or what it draws next counts as seen

			if (sizing.given.isNotEmpty()) {
				val size = sized(sizing.own, frame)

				repository.ask { source.resize(size) } // ponytail: once, as the PC that shows it next gives it its own size anyway
			}
		}
	}

	/** Closes the lines, that of what was typed once all of it got there. */
	private fun hangUp() {
		source.stopWatching()
		repository.ask { source.stopTyping() }
	}

	/** Shows the session as it is now, or as it came in [seen], in the size it is to have. */
	private suspend fun bring(sizing: Sizing, seen: Frame? = null): Frame = withContext(NonCancellable) {
		var next = seen ?: source.frame(place)
		fits = sizing.keeps(next.size, System.currentTimeMillis()) && fits

		if (fits && session?.asleep != true) { // until it wakes it has the few rows of its notice, none of its own
			val size = sized(room, next)

			if (next.size != size) {
				sizing.given += size
				next = source.frame(place, size)
			}
		} else if (next.size != sizing.own) {
			next = source.frame(place, sized(sizing.own, next))
			sizing.given.clear()
		}

		if (next.history == 0) {
			live()
		}

		frame = next
		next
	}

	/** The [size] to give the session that shows [frame]. A shell gets no fewer rows: it would lose its last ones, as it draws none anew. */
	private fun sized(size: IntSize, frame: Frame?): IntSize {
		if (session?.shell != true || frame == null || frame.scrollsItself) {
			return size
		}

		return IntSize(size.width, maxOf(size.height, frame.size.height)) // ponytail: until cvt 1.1.0, which moves them to the history
	}

	/** Takes in how many columns and rows the phone has [room] for, and the pixels of a [cell] of them. */
	fun measured(room: IntSize, cell: IntSize) {
		this.room = room
		source.cell = cell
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

		repository.ask {
			try {
				while (typed.isNotEmpty()) {
					source.type(typed.first(), asleep = session?.asleep == true)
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

	/** Scrolls [steps] up, down for less than 0, by what scrolls the session: its history here, or its program (term.wheel in internal/ui). */
	fun scroll(steps: Int) {
		val shown = frame ?: return

		if (!shown.scrollsItself) {
			val now = if (scrolled) place.back + shown.pushed - place.pushed else 0

			val back = (now + steps).coerceIn(0, shown.history)

			place = if (back == 0) Place() else Place(back, shown.pushed)

			return
		}

		owed += steps

		if (owed != steps) {
			return // the request before it, still waiting, takes these too
		}

		repository.ask {
			val notches = owed
			owed = 0

			if (shown.mouse) {
				val wheel = Input.Mouse("wheel", if (notches > 0) 4 else 5, shown.size.width / 2, shown.size.height / 2)

				coroutineScope {
					// all at once: they are the same, and each would wait for the one before it
					repeat(abs(notches)) {
						launch { source.scroll(wheel) }
					}
				}
			} else {
				source.scroll(Input.Key(if (notches > 0) UP else DOWN, times = abs(notches) * WHEEL))
			}
		}
	}

	/** Back from the history to where typing goes. */
	fun live() {
		place = Place()
	}
}
