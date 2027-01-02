package pando.components

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import pando.data.Account

/**
 * What a menu offers, with a [note] at its end, which leads to [more] of its kind where there is.
 * One [apart] has a line over it, a profile the [account] it spends and a mark when it is the [active] one.
 */
class Choice(
	val label: String,
	val note: String = "",
	val more: Menu? = null,
	val apart: Boolean = false,
	val account: Account? = null,
	val active: Boolean? = null,
	val run: () -> Unit,
)

class Menu(val title: String, val choices: List<Choice>) {
	constructor(title: String, offer: MutableList<Choice>.() -> Unit) : this(title, buildList(offer))
}

/** Offers [menu] from the bottom of the screen. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun MenuSheet(menu: Menu, onMore: (Menu) -> Unit, onDismiss: () -> Unit) {
	ModalBottomSheet(onDismissRequest = onDismiss, sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)) {
		Text(
			text = menu.title,
			style = MaterialTheme.typography.titleMedium,
			modifier = Modifier.padding(start = 16.dp, end = 16.dp, bottom = 8.dp),
		)

		LazyColumn {
			items(menu.choices) { choice ->
				if (choice.apart) {
					HorizontalDivider(Modifier.padding(horizontal = 16.dp, vertical = 4.dp))
				}

				ChoiceRow(choice, onMore) {
					onDismiss()
					choice.run() // which may ask on
				}
			}
		}
	}
}

@Composable
private fun ChoiceRow(choice: Choice, onMore: (Menu) -> Unit, onPick: () -> Unit) {
	Row(Modifier.fillMaxWidth().height(IntrinsicSize.Min).heightIn(min = 48.dp)) {
		Box(
			contentAlignment = Alignment.CenterStart,
			modifier = Modifier.weight(1f).fillMaxHeight().clickable(role = Role.Button, onClick = onPick),
		) {
			if (choice.active == null) {
				Text(choice.label, Modifier.padding(horizontal = 16.dp, vertical = 8.dp))
			} else {
				ProfileRow(choice.label, choice.active, choice.account)
			}
		}

		if (choice.more != null) {
			Box(
				contentAlignment = Alignment.CenterEnd,
				modifier = Modifier
					.fillMaxHeight()
					.clickable(onClickLabel = "Profiles", role = Role.Button) { onMore(choice.more) }
					.padding(horizontal = 16.dp),
			) {
				Note("${choice.note} ›")
			}
		} else if (choice.note.isNotEmpty()) {
			Column(Modifier.align(Alignment.CenterVertically).padding(horizontal = 16.dp)) { Note(choice.note) }
		}
	}
}

@Composable
private fun Note(text: String) {
	Text(text, color = MaterialTheme.colorScheme.onSurfaceVariant)
}
