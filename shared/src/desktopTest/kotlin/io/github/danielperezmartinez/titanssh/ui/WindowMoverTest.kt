package io.github.danielperezmartinez.titanssh.ui

import java.awt.Point
import kotlin.test.Test
import kotlin.test.assertEquals

class WindowMoverTest {
    @Test
    fun the_mouse_holds_the_window_where_it_was_pressed() {
        assertEquals(Point(400, 290), WindowMover.heldAt(Point(500, 300), 100, 10, 1000, 1000))
    }

    @Test
    fun a_window_pulled_off_maximized_keeps_the_mouse_on_the_same_part() {
        // Pressed at three quarters of a 1600 wide window, now 800 wide.
        assertEquals(Point(600, 12), WindowMover.heldAt(Point(1200, 20), 1200, 8, 1600, 800))
    }
}
