package pando.components

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import pando.data.Account
import pando.data.Limit
import pando.theme.pandoColors

/** From this size of text on, the limits go under the name: beside it there is no room for them. */
private const val LARGE_TEXT = 1.3f

/** The profile [name] with a mark when it is the [active] one, and what is used of its [account] (roomRows in internal/ui). */
@Composable
fun ProfileRow(name: String, active: Boolean, account: Account?) {
	val modifier = Modifier.fillMaxWidth().padding(end = 16.dp, top = 8.dp, bottom = 8.dp)

	if (LocalDensity.current.fontScale < LARGE_TEXT) {
		Row(modifier) {
			Names(name, active, account, Modifier.width(128.dp))
			Limits(account, Modifier.weight(1f))
		}
	} else {
		Column(modifier) {
			Names(name, active, account)
			Limits(account, Modifier.padding(start = 32.dp))
		}
	}
}

@Composable
private fun Names(name: String, active: Boolean, account: Account?, modifier: Modifier = Modifier) {
	Row(modifier) {
		Text(
			text = if (active) "●" else "",
			color = pandoColors().rest,
			textAlign = TextAlign.Center,
			modifier = Modifier.width(32.dp),
		)

		Column {
			Text(name, maxLines = 1, overflow = TextOverflow.Ellipsis)

			if (!account?.plan.isNullOrEmpty()) {
				Small(account.plan)
			}
		}
	}
}

@Composable
private fun Limits(account: Account?, modifier: Modifier) {
	val now = System.currentTimeMillis()

	Column(modifier, verticalArrangement = Arrangement.spacedBy(4.dp)) {
		for (limit in account?.windows.orEmpty()) {
			Row(verticalAlignment = Alignment.CenterVertically) {
				Small(limit.label, Modifier.width(ems(2f)))
				Meter(limit, account!!.beside(limit), Modifier.weight(1f))
				Small("%.0f%%".format(limit.percent), Modifier.width(ems(3.3f)), pandoColors().level(limit.percent), TextAlign.End)
				Small(limit.left(now), Modifier.width(ems(4.7f)), align = TextAlign.End)
			}
		}

		if (!account?.note.isNullOrEmpty()) {
			Small(account.note)
		}
	}
}

/** What is used of [limit], with a tick where each of [others] is. */
@Composable
private fun Meter(limit: Limit, others: List<Limit>, modifier: Modifier) {
	val colors = pandoColors()

	Canvas(modifier.height(12.dp)) {
		fun line(to: Float, color: Color, width: Dp) = drawLine(color, Offset(0f, center.y), Offset(size.width * to, center.y), width.toPx())

		line(1f, colors.line, 1.dp)
		line(limit.percent.coerceIn(0f, 100f) / 100, colors.level(limit.percent), 3.dp)

		for (other in others.filter { it.percent > 0 }) {
			val x = size.width * other.percent.coerceAtMost(100f) / 100

			drawLine(colors.level(other.percent), Offset(x, 0f), Offset(x, size.height), 2.dp.toPx())
		}
	}
}

@Composable
private fun Small(
	text: String,
	modifier: Modifier = Modifier,
	color: Color = MaterialTheme.colorScheme.onSurfaceVariant,
	align: TextAlign = TextAlign.Start,
) {
	Text(
		text = text,
		color = color,
		textAlign = align,
		style = MaterialTheme.typography.bodySmall,
		maxLines = 1,
		overflow = TextOverflow.Ellipsis,
		modifier = modifier,
	)
}

/** A width of [count] times the size of small text, which grows more than the larger one does. */
@Composable
private fun ems(count: Float): Dp = with(LocalDensity.current) { MaterialTheme.typography.bodySmall.fontSize.toDp() } * count
