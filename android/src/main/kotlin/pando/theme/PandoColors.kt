package pando.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color
import pando.data.Session
import pando.data.SessionState

/** The colors of the TUI that say something (internal/ui/theme.go), as a phone's own may all be gray. */
class PandoColors(
	private val error: Color,
	private val warn: Color,
	val attention: Color,
	private val accent: Color,
	val rest: Color,
	private val ignored: Color,
	/** The rows of sessions that call, by the color of their mark. */
	private val errorRow: Color,
	private val warnRow: Color,
	private val attentionRow: Color,
	/** The lines of the tree. */
	val line: Color,
	/** The hosts, in the order of the setting. */
	private val hosts: List<Color>,
) {
	/** The color of [session]'s mark. */
	fun of(session: Session): Color = when (session.state) {
		SessionState.BLOCKED -> error
		SessionState.LIMIT -> warn
		SessionState.RUNNING -> if (session.commands) accent else warn
		SessionState.DONE, SessionState.FLAG -> attention
		SessionState.WATCH -> accent
		SessionState.IDLE -> rest
		SessionState.EXITED, SessionState.ASLEEP -> ignored
	}

	/** The color under a row of a session in [state]. */
	fun under(state: SessionState): Color = when (state) {
		SessionState.BLOCKED, SessionState.EXITED -> errorRow
		SessionState.LIMIT -> warnRow
		SessionState.DONE, SessionState.FLAG -> attentionRow
		else -> Color.Transparent
	}

	/** The color of a limit that is used to [percent]. */
	fun level(percent: Float): Color = when {
		percent >= 90 -> error
		percent >= 75 -> warn
		else -> accent
	}

	/** The color of host number [place] in the setting. */
	fun host(place: Int): Color = hosts[maxOf(place, 0) % hosts.size]
}

@Composable
fun pandoColors(): PandoColors = if (isSystemInDarkTheme()) NIGHT else DAY

private val DAY = PandoColors(
	error = Color(0xffbc000a),
	warn = Color(0xff925500),
	attention = Color(0xff862f95),
	accent = Color(0xff1a1a1a),
	rest = Color(0xff8c8c8c),
	ignored = Color(0xffa3a3a3),
	errorRow = Color(0xffedd4d4),
	warnRow = Color(0xfff0e2c8),
	attentionRow = Color(0xffe2d9e8),
	line = Color(0xffc4c4c8),
	hosts = listOf(Color(0xff0066bf), Color(0xff1b7a2a), Color(0xff862f95), Color(0xff9e6a03)),
)

private val NIGHT = PandoColors(
	error = Color(0xfff48771),
	warn = Color(0xffd1ab00),
	attention = Color(0xffbb95df),
	accent = Color(0xff3994bc),
	rest = Color(0xff7a7a7a),
	ignored = Color(0xff666666),
	errorRow = Color(0xff4f342e),
	warnRow = Color(0xff4a3f1e),
	attentionRow = Color(0xff3d3248),
	line = Color(0xff45474b),
	hosts = listOf(Color(0xff6cb8dc), Color(0xff73c991), Color(0xffbb95df), Color(0xffe5ba7d)),
)
