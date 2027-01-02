package pando.theme

import androidx.compose.ui.Alignment
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.style.LineHeightStyle
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp
import pando.R

/**
 * The text of a session that takes the phone's size, and the largest in one that
 * keeps its own. The font is Adwaita Mono, as Android's own has none of the
 * lines and marks agents draw, and what fills in for them is of other widths.
 */
val TERMINAL_TEXT = TextStyle(
	fontFamily = FontFamily(Font(R.font.mono)),
	fontSize = 12.sp,
	lineHeight = 1.25.em,
	lineHeightStyle = LineHeightStyle(LineHeightStyle.Alignment.Center, LineHeightStyle.Trim.None),
)
