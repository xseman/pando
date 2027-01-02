package pando.data

import android.os.SystemClock
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.unit.IntSize
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.IOException
import java.net.SocketTimeoutException

/** What session [id] draws, and the way to type into it: over lines of its own, where waiting for it holds up nothing else. */
class SessionRepository(private val id: String, private val daemon: Daemon) {
	private val watching = Line(daemon)
	private val typing = Line(daemon)

	/** The images its programs drew, by their id. */
	var pictures by mutableStateOf<Map<Int, Picture>>(emptyMap())
		private set

	/** The change of them the phone is up to. */
	private var changes = 0L

	/** Whether there may be more of them than what it draws should wait for. */
	var behind by mutableStateOf(true)
		private set

	/** The pixels of a cell, by which a program sizes its images. */
	var cell = IntSize.Zero

	/** When the last text that was typed got there. */
	private var texted = 0L

	/** Whether [frame] can wait for the next one. */
	val waits get() = daemon.keeps

	/** What the session shows at [place], in [size] or its own for none, and only once it is another than [after]. */
	suspend fun frame(place: Place, size: IntSize = IntSize.Zero, after: Long = 0): Frame {
		val params = json(
			"id" to id,
			"cols" to size.width,
			"rows" to size.height,
			"scroll" to place.back,
			"pushed" to place.pushed,
			"after" to after,
		)

		if (!behind) {
			params.askImages() // ponytail: one drawn from now on comes with the text, which waits for it
		}

		try {
			val answer = watching.call("session.screen", params, patience = if (after == 0L) PATIENCE else FOREVER)

			return withContext(Dispatchers.Default) {
				reading {
					val result = answer.getJSONObject("result")

					if (params.has("graphics")) {
						take(result)
					}

					Frame(result, place)
				}
			}
		} catch (e: SocketTimeoutException) {
			behind = true // or it took too long for them
			throw e
		}
	}

	/**
	 * Brings the images there are by now, however long that takes: over a connection of its own, past which the text goes on.
	 *
	 * ponytail: all in one answer, up to 64 MB of them (kittyKeep in internal/daemon), which a phone with little memory may not stand.
	 */
	suspend fun loadPictures() {
		while (behind) {
			try {
				val answer = daemon.call("session.screen", json("id" to id).askImages(), patience = FOREVER)

				withContext(Dispatchers.Default) {
					reading { take(answer.getJSONObject("result")) }
				}

				behind = false
			} catch (_: IOException) {
				delay(1_000) // MachineRepository says why
			}
		}
	}

	/** Has the answer bring what became of the images since [changes], for [take]. */
	private fun JSONObject.askImages(): JSONObject =
		put("graphics", true).put("cell_width", cell.width).put("cell_height", cell.height).put("graphics_from", changes)

	private fun take(result: JSONObject) {
		pictures = pictures.after(result.optString("graphics"))
		changes = result.optLong("graphics_next")
	}

	/** Gives the session [size]. */
	suspend fun resize(size: IntSize) {
		try {
			daemon.call("session.screen", json("id" to id, "cols" to size.width, "rows" to size.height))
		} catch (_: Refused) {
			// It was killed.
		}
	}

	/** Types [input], for which a session [asleep] wakes. */
	suspend fun type(input: Input, asleep: Boolean) {
		if (input == Input.Key(ENTER)) {
			delay(texted + 150 - SystemClock.uptimeMillis()) // codex takes one within 120 ms of text for a newline of it
		}

		typing.call("session.input", input.fields().put("id", id).put("wake", true), patience = if (asleep) WAKING else PATIENCE)

		if (input is Input.Text) {
			texted = SystemClock.uptimeMillis()
		}
	}

	/** Scrolls its program by [input], for which none wakes. */
	suspend fun scroll(input: Input) {
		typing.call("session.input", input.fields().put("id", id))
	}

	fun stopWatching() = watching.close()

	fun stopTyping() = typing.close()
}
