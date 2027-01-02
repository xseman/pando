package pando.screens.sessions

import androidx.compose.foundation.background
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.unit.dp
import pando.theme.pandoColors

/** How far a level of the tree is from the one it hangs on. */
val LEVEL = 20.dp

/** As low as a finger still hits the row it means. */
val ROW_HEIGHT = 36.dp

/** What is between two projects, so much more than between their rows that the eye tells them apart. */
private val GAP = 24.dp

/** A row that hangs on the lines of the tree before it. */
@Composable
fun TreeRow(
	node: TreeNode,
	line: Color,
	tint: Color = Color.Transparent,
	onClick: (() -> Unit)? = null,
	onActions: (() -> Unit)? = null,
	content: @Composable RowScope.() -> Unit,
) {
	val above = pandoColors().line
	val touch = if (onClick == null) Modifier else Modifier.combinedClickable(onLongClickLabel = "Actions", onLongClick = onActions, onClick = onClick)

	Row(
		verticalAlignment = Alignment.CenterVertically,
		modifier = Modifier
			.padding(top = if (node.apart) GAP else 0.dp)
			.fillMaxWidth()
			.background(tint)
			.then(touch)
			.heightIn(min = if (node.item is TreeItem.Started) 28.dp else ROW_HEIGHT)
			.drawBehind { tree(node, line, above) }
			.padding(start = 12.dp + LEVEL * (node.depth + 1)),
		content = content,
	)
}

/**
 * Draws the lines of the tree by a row: those that go past it, the one it hangs on, and for a heading the one that starts under it. To
 * a host's part leads one from [above].
 */
private fun DrawScope.tree(node: TreeNode, color: Color, above: Color) {
	fun x(level: Int) = (22.dp + LEVEL * level).toPx()

	fun down(level: Int, span: ClosedFloatingPointRange<Float>, ink: Color = color) {
		drawLine(ink, Offset(x(level), span.start), Offset(x(level), span.endInclusive), 1.dp.toPx())
	}

	val middle = size.height / 2

	if (node.depth < 0) {
		val part = node.item is TreeItem.Project && node.item.part
		val open = node.on and 1 != 0

		if (part) {
			down(0, 0f..middle, above)
		}

		if (open) {
			down(0, middle..size.height)
		}

		if (open || part) {
			drawCircle(color, 3.dp.toPx(), Offset(x(0), middle))
		}

		return
	}

	for (level in 0..node.depth) {
		val goesOn = node.on shr level and 1 != 0

		if (goesOn || level == node.depth) {
			down(level, 0f..(if (goesOn) size.height else middle))
		}
	}

	drawLine(color, Offset(x(node.depth), middle), Offset(x(node.depth) + 10.dp.toPx(), middle), 1.dp.toPx())
}
