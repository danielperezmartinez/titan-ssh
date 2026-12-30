package io.github.danielperezmartinez.titanssh.ui

import java.awt.Frame
import java.awt.GraphicsConfiguration
import java.awt.MouseInfo
import java.awt.Point
import java.awt.Rectangle
import java.awt.Toolkit
import kotlin.math.roundToInt

/**
 * Does to [window], a window of a remote app, what the app's own title bar
 * asked of it (`AppsCodec.ACTION_*`, ADR-0034). With [bare] (no frame of this
 * system's) maximized is the bounds of the screen's free area, not the
 * system's state: AWT would cover the taskbar with it.
 */
internal class WindowMover(private val window: Frame, private val bare: Boolean) {
    private var restored: Rectangle? = null
    private var grab: Grab? = null

    /** The press that may move the window: where in it, and on which width. */
    private class Grab(val x: Int, val y: Int, val width: Int)

    /** Whether the held press moves this window: the app gets nothing of it. */
    var moving = false
        private set

    val maximized: Boolean
        get() = if (bare) restored != null else window.extendedState and Frame.MAXIMIZED_BOTH == Frame.MAXIMIZED_BOTH

    /** The primary button went down at [mouse] of the screen (the event's: by now it may be elsewhere). */
    fun press(mouse: Point) {
        grab = Grab(mouse.x - window.x, mouse.y - window.y, window.width)
    }

    /** The primary button is up. */
    fun release() {
        if (moving) follow()
        grab = null
        moving = false
    }

    /** The held press moves the window from now on; nothing if it is up already. */
    fun startMove() {
        if (grab == null) return
        moving = true
        follow()
    }

    /** Puts the window under the mouse, held where it was pressed. */
    fun follow() {
        val g = grab ?: return
        val mouse = mouse() ?: return
        window.location = heldAt(mouse, g.x, g.y, g.width, window.width)
    }

    fun minimize() {
        window.extendedState = window.extendedState or Frame.ICONIFIED
    }

    fun maximize() {
        if (maximized) return
        if (bare) {
            restored = window.bounds
            window.bounds = freeArea(window.graphicsConfiguration)
        } else {
            window.extendedState = window.extendedState or Frame.MAXIMIZED_BOTH
        }
    }

    fun restore() {
        if (bare) {
            restored?.let { window.bounds = it }
            restored = null
        } else {
            window.extendedState = window.extendedState and Frame.MAXIMIZED_BOTH.inv()
        }
    }

    private fun mouse(): Point? = runCatching { MouseInfo.getPointerInfo()?.location }.getOrNull()

    companion object {
        /**
         * Where a window of [width] goes so that the mouse holds it at ([grabX],
         * [grabY]), the point pressed when it was [pressedWidth] wide: a window
         * pulled off its maximized size keeps the mouse at the same part of it.
         */
        fun heldAt(mouse: Point, grabX: Int, grabY: Int, pressedWidth: Int, width: Int): Point {
            val x = if (pressedWidth <= 0 || pressedWidth == width) grabX else (grabX * (width / pressedWidth.toDouble())).roundToInt()
            return Point(mouse.x - x, mouse.y - grabY)
        }
    }
}

/** What the taskbar and the like leave of [screen], in AWT units. */
internal fun freeArea(screen: GraphicsConfiguration): Rectangle {
    val insets = Toolkit.getDefaultToolkit().getScreenInsets(screen)
    val b = screen.bounds
    return Rectangle(b.x + insets.left, b.y + insets.top, b.width - insets.left - insets.right, b.height - insets.top - insets.bottom)
}
