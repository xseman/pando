package pando.components

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp

/** What a menu offers, with a [note] that tells it from its like. */
class Choice(
	val label: String,
	val note: String = "",
	val run: () -> Unit,
)

class Menu(val title: String, val choices: List<Choice>) {
	constructor(title: String, offer: MutableList<Choice>.() -> Unit) : this(title, buildList(offer))
}

/** Offers [menu] from the bottom of the screen. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun MenuSheet(menu: Menu, onDismiss: () -> Unit) {
	ModalBottomSheet(onDismissRequest = onDismiss, sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)) {
		Text(
			text = menu.title,
			style = MaterialTheme.typography.titleMedium,
			modifier = Modifier.padding(start = 16.dp, end = 16.dp, bottom = 8.dp),
		)

		LazyColumn {
			items(menu.choices) { choice ->
				ListItem(
					onClick = {
						onDismiss()
						choice.run() // which may ask on
					},
					colors = ListItemDefaults.colors(containerColor = Color.Transparent),
				) {
					Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
						Text(choice.label)
						Text(choice.note, color = MaterialTheme.colorScheme.onSurfaceVariant)
					}
				}
			}
		}
	}
}
