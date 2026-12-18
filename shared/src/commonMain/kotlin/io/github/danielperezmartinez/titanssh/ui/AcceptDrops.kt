package io.github.danielperezmartinez.titanssh.ui

import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import io.github.danielperezmartinez.titanssh.terminal.Dropped

/**
 * Takes what another app drops here (ADR-0039): files, folders, an image or text, dragged from a
 * file manager or a browser on the desktop, or from another app in split screen on Android.
 * [onDrop] gets the point in pixels of this window's root (on Android, of the view) and what was
 * dropped; it says whether it took it. [enabled] says whether drops are taken now.
 */
@Composable
expect fun Modifier.acceptDrops(enabled: () -> Boolean, onDrop: (x: Int, y: Int, items: List<Dropped>) -> Boolean): Modifier
