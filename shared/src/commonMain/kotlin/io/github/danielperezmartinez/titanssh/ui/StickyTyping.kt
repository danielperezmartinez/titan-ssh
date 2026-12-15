package io.github.danielperezmartinez.titanssh.ui

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.setValue
import io.github.danielperezmartinez.titanssh.terminal.AgentFrame
import io.github.danielperezmartinez.titanssh.terminal.InputKeys
import io.github.danielperezmartinez.titanssh.terminal.KeyBarAction
import io.github.danielperezmartinez.titanssh.terminal.KeyBarKey
import io.github.danielperezmartinez.titanssh.terminal.MousepadTyping

/**
 * The phone's typing on a destination's desktop: the key bar and the system
 * keyboard, with the bar's modifiers held ([sticky], `InputKeys.MOD_*`) for the
 * next key or character. Frames go out through [send].
 */
internal class StickyTyping(private val send: (AgentFrame) -> Unit) {
    var sticky by mutableIntStateOf(0)
        private set

    // Win was toggled on and nothing was typed since: toggling it off taps it
    // alone, which opens the Start menu, as on a real keyboard.
    private var winAlone = false

    fun key(key: Int) = send(AgentFrame.Key(key, consume()))

    fun text(text: String) = MousepadTyping.typed(text, consume()).forEach(send)

    /** A key bar key: a modifier toggles, the rest go out with the sticky ones; [clipboard] is read to paste. */
    fun press(key: KeyBarKey, clipboard: () -> String?) {
        when (val action = key.action) {
            is KeyBarAction.Modifier -> toggle(action.mod)
            KeyBarAction.Paste -> clipboard()?.let { MousepadTyping.pasted(it).forEach(send) }
            else -> key.desktopFrames(consume())?.forEach(send)
        }
    }

    private fun consume(): Int = sticky.also {
        sticky = 0
        winAlone = false
    }

    private fun toggle(mod: Int) {
        if (sticky and mod != 0) {
            sticky = sticky and mod.inv()
            if (mod == InputKeys.MOD_META && winAlone) send(AgentFrame.Key(InputKeys.META))
            if (mod == InputKeys.MOD_META) winAlone = false
        } else {
            sticky = sticky or mod
            winAlone = mod == InputKeys.MOD_META
        }
    }
}
