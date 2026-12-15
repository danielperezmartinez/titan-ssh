package io.github.danielperezmartinez.titanssh.ui

import androidx.compose.runtime.Composable
import io.github.danielperezmartinez.titanssh.config.PublishedApp
import io.github.danielperezmartinez.titanssh.terminal.RemoteAppWindow
import io.github.danielperezmartinez.titanssh.terminal.RemoteCatalogApp
import io.github.danielperezmartinez.titanssh.terminal.SessionTab

/** How a phone shows remote apps as its own (ADR-0035): a screen per window, and launcher shortcuts. */
interface RemoteAppOpener {
    /** Brings [window] of [tab] to the front, as an app of its own. */
    fun open(tab: SessionTab, window: RemoteAppWindow)

    /** Asks the launcher for a shortcut that opens [app], with the icon [entry] has. */
    fun pin(tab: SessionTab, app: PublishedApp, entry: RemoteCatalogApp?)

    /** Tells the user that a shortcut's session is no longer there. */
    fun sessionGone()
}

/** The phone's opener; null on the desktop, where every window opens on its own (ADR-0034). */
@Composable
expect fun remoteAppOpener(): RemoteAppOpener?
