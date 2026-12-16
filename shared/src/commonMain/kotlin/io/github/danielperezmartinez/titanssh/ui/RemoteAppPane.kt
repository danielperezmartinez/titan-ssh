package io.github.danielperezmartinez.titanssh.ui

import io.github.danielperezmartinez.titanssh.terminal.AppsRect
import io.github.danielperezmartinez.titanssh.terminal.RemoteAppWindow
import io.github.danielperezmartinez.titanssh.terminal.ScreenViewport
import kotlin.math.abs
import kotlin.math.roundToInt

/**
 * The part of [RemoteAppWindow]'s frame a phone shows: its client area, grown
 * to take in the menus that stick out of it, so an open menu zooms the view out
 * instead of being cut.
 */
internal fun RemoteAppWindow.shownArea(): AppsRect {
    var x0 = content.x
    var y0 = content.y
    var x1 = content.x + content.width
    var y1 = content.y + content.height
    for (r in shape) {
        x0 = minOf(x0, r.x)
        y0 = minOf(y0, r.y)
        x1 = maxOf(x1, r.x + r.width)
        y1 = maxOf(y1, r.y + r.height)
    }
    return AppsRect(x0, y0, x1 - x0, y1 - y0)
}

/**
 * [area] of a remote window's frame on a view of [viewW]×[viewH], fitted and
 * then magnified [zoom] times around the point ([focusX], [focusY]) of the area.
 */
internal class RemoteAppPane(
    private val viewW: Float,
    private val viewH: Float,
    val area: AppsRect,
    val zoom: Float = 1f,
    focusX: Float = area.width / 2f,
    focusY: Float = area.height / 2f,
) {
    // A window drawn for this view misses its size by the rounding of a pixel: shown as it is, not resampled.
    private val exact = area.width > 0 && area.height > 0 &&
        abs(minOf(viewW / area.width, viewH / area.height) - 1f) < EXACT_WITHIN
    private val viewport = ScreenViewport(viewW, viewH, area.width, area.height, zoom, focusX, focusY, actualSize = exact)

    /** View pixels per pixel of the host. */
    val scale: Float get() = viewport.scale

    /** Where the frame's own top-left corner lands in the view. */
    val left: Float get() = aligned(viewport.offsetX) - area.x * scale
    val top: Float get() = aligned(viewport.offsetY) - area.y * scale

    private fun aligned(offset: Float) = if (scale == 1f) offset.roundToInt().toFloat() else offset

    /** The pixel of the frame under view point ([x], [y]), kept in the area. */
    fun toFrame(x: Float, y: Float): Pair<Int, Int> {
        val (px, py) = viewport.toScreen(x, y)
        return area.x + px to area.y + py
    }

    /**
     * This pane after two fingers moved their middle from ([fromX], [fromY]) to
     * ([toX], [toY]) and spread [ratio] times: what was under them stays there.
     */
    fun pinched(fromX: Float, fromY: Float, toX: Float, toY: Float, ratio: Float, maxZoom: Float): RemoteAppPane {
        if (scale <= 0f) return this
        val newZoom = (zoom * ratio).coerceIn(1f, maxZoom)
        val newScale = scale / zoom * newZoom
        val heldX = (fromX - viewport.offsetX) / scale
        val heldY = (fromY - viewport.offsetY) / scale
        val moved = RemoteAppPane(viewW, viewH, area, newZoom, heldX - (toX - viewW / 2f) / newScale, heldY - (toY - viewH / 2f) / newScale)
        // The focus of what really shows, so a pan stops at the edge instead of piling up past it.
        return RemoteAppPane(viewW, viewH, area, newZoom, moved.shownX, moved.shownY)
    }

    /** The point of the area in the middle of the view. */
    val shownX: Float get() = if (scale <= 0f) area.width / 2f else (viewW / 2f - viewport.offsetX) / scale
    val shownY: Float get() = if (scale <= 0f) area.height / 2f else (viewH / 2f - viewport.offsetY) / scale

    private companion object {
        const val EXACT_WITHIN = 0.01f
    }
}

/**
 * The size the host's window takes to fill a view of [viewW]×[viewH] pixels at
 * [density] (ADR-0035): a logical pixel of the host per dp, so its text reads
 * like the phone's. Null while the view is too small to be a window.
 */
internal fun phoneWindowSize(viewW: Int, viewH: Int, density: Float): Pair<Int, Int>? {
    if (density <= 0f) return null
    val w = (viewW / density).roundToInt()
    val h = (viewH / density).roundToInt()
    return if (w < MIN_WINDOW_SIDE || h < MIN_WINDOW_SIDE) null else w to h
}

private const val MIN_WINDOW_SIDE = 120
