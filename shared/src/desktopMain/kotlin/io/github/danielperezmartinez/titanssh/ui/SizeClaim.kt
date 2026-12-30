package io.github.danielperezmartinez.titanssh.ui

import androidx.compose.ui.unit.DpSize
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import java.awt.Dimension

/**
 * Whether this computer gives a remote window its size. Several computers may
 * show the same window, and each would put its own size back when another
 * changes it (a maximized or tiled one cannot follow). It belongs to the one
 * being used: a window asks for its size when the user enters it, clicks or
 * types in it, never only because the remote one changed. The focus alone does
 * not tell, as each computer has its own.
 */
internal class SizeClaim(private val clock: () -> Long = System::currentTimeMillis) {
    private var view = IntSize.Zero
    private var remote = IntSize.Zero
    private var changedAt = 0L
    private var usedAt: Long? = null

    // Asked for already with the remote window at this size: the app may not take it.
    private var asked: Pair<IntSize, IntSize>? = null

    /** The client area of this window is [size] now. */
    fun shown(size: IntSize) {
        view = size
        changedAt = clock()
        forgetIfEqual()
    }

    /** The remote window's is. */
    fun remote(size: IntSize) {
        if (size == remote) return
        remote = size
        changedAt = clock()
        forgetIfEqual()
    }

    /** The user is at this window: the size to ask for, null if there is nothing to ask. */
    fun used(): IntSize? {
        val now = clock()
        usedAt = now
        if (view == IntSize.Zero || remote == IntSize.Zero || view == remote) return null
        // One of the two may still be following the other.
        if (now - changedAt < FOLLOW_MILLIS) return null
        val ask = view to remote
        if (ask == asked) return null
        asked = ask
        return view
    }

    /** Whether the user did something here just now, so a change of the remote window is likely its answer. */
    val inUse: Boolean
        get() = usedAt?.let { clock() - it < IN_USE_MILLIS } == true

    private fun forgetIfEqual() {
        if (view == remote) asked = null
    }

    companion object {
        const val FOLLOW_MILLIS = 1000L
        const val IN_USE_MILLIS = 3000L

        /** [size] of a whole window, no bigger than the [free] area of its screen (AWT's units, which are dp). */
        fun within(size: DpSize, free: Dimension): DpSize {
            if (free.width <= 0 || free.height <= 0) return size
            return DpSize(minOf(size.width, free.width.dp), minOf(size.height, free.height.dp))
        }
    }
}
