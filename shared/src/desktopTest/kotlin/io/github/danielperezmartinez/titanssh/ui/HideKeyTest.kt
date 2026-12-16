package io.github.danielperezmartinez.titanssh.ui

import androidx.compose.ui.InternalComposeUiApi
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEvent
import androidx.compose.ui.input.key.KeyEventType
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

@OptIn(InternalComposeUiApi::class)
class HideKeyTest {
    private fun event(key: Key, type: KeyEventType, shift: Boolean = true) =
        KeyEvent(key, type, 'H'.code, isCtrlPressed = true, isAltPressed = true, isShiftPressed = shift)

    @Test
    fun it_acts_once_and_the_app_gets_none_of_it() {
        var times = 0
        val key = HideKey()
        fun takes(e: KeyEvent) = key.takes(e) { times++ }
        assertFalse(takes(event(Key.ShiftLeft, KeyEventType.KeyDown)))
        assertTrue(takes(event(Key.H, KeyEventType.KeyDown)))
        // What AWT types for it, its repetition and its release.
        assertTrue(takes(event(Key.Unknown, KeyEventType.Unknown)))
        assertTrue(takes(event(Key.H, KeyEventType.KeyDown)))
        assertTrue(takes(event(Key.H, KeyEventType.KeyUp)))
        assertEquals(1, times)
        assertFalse(takes(event(Key.Unknown, KeyEventType.Unknown)))
        assertFalse(takes(event(Key.H, KeyEventType.KeyDown, shift = false)))
        assertEquals(1, times)
    }
}
