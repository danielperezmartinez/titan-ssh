package io.github.danielperezmartinez.titanssh.ui

import androidx.compose.ui.unit.DpSize
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import java.awt.Dimension
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class SizeClaimTest {
    private var now = 10_000L
    private val big = IntSize(1920, 1009)
    private val small = IntSize(1354, 708)

    private fun claim(view: IntSize, remote: IntSize) = SizeClaim { now }.apply {
        shown(view)
        remote(remote)
    }

    private fun later() {
        now += SizeClaim.FOLLOW_MILLIS
    }

    @Test
    fun theComputerInUseTakesTheSizeAndTheOtherLetsIt() {
        val desk = claim(big, big)
        val laptop = claim(small, big)
        later()
        assertEquals(small, laptop.used())
        laptop.remote(small)
        desk.remote(small)
        assertFalse(desk.inUse)
        later()
        assertNull(laptop.used())
        // Back at the desk, whose window never lost its focus.
        assertEquals(big, desk.used())
        laptop.remote(big)
        desk.remote(big)
        later()
        assertEquals(small, laptop.used())
    }

    @Test
    fun aSizeTheAppDoesNotTakeIsAskedOnce() {
        val c = claim(small, big)
        later()
        assertEquals(small, c.used())
        later()
        assertNull(c.used())
        c.shown(IntSize(1200, 700))
        later()
        assertEquals(IntSize(1200, 700), c.used())
    }

    @Test
    fun nothingIsAskedWhileOneFollowsTheOther() {
        val c = claim(small, small)
        later()
        c.remote(big)
        assertNull(c.used())
        c.shown(big)
        later()
        assertNull(c.used())
    }

    @Test
    fun nothingIsAskedBeforeBothSizesAreKnown() {
        val c = SizeClaim { now }
        assertNull(c.used())
        c.remote(big)
        later()
        assertNull(c.used())
    }

    @Test
    fun useIsRecentForAWhile() {
        val c = claim(small, small)
        assertFalse(c.inUse)
        c.used()
        assertTrue(c.inUse)
        now += SizeClaim.IN_USE_MILLIS
        assertFalse(c.inUse)
    }

    @Test
    fun aWindowIsNoBiggerThanItsScreen() {
        val free = Dimension(1366, 740)
        assertEquals(DpSize(1366.dp, 740.dp), SizeClaim.within(DpSize(1920.dp, 1037.dp), free))
        assertEquals(DpSize(800.dp, 740.dp), SizeClaim.within(DpSize(800.dp, 900.dp), free))
        assertEquals(DpSize(800.dp, 600.dp), SizeClaim.within(DpSize(800.dp, 600.dp), free))
        assertEquals(DpSize(800.dp, 600.dp), SizeClaim.within(DpSize(800.dp, 600.dp), Dimension(0, 0)))
    }
}
