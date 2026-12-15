package io.github.danielperezmartinez.titanssh.terminal

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

/**
 * The open remote apps tabs (ADR-0034), for the desktop app to give each of
 * their windows a window of its own, outside the tab's pane.
 */
object RemoteAppsHub {
    private val _tabs = MutableStateFlow<List<SessionTab>>(emptyList())
    val tabs: StateFlow<List<SessionTab>> = _tabs.asStateFlow()

    internal fun add(tab: SessionTab) = _tabs.update { if (tab in it) it else it + tab }

    internal fun remove(tab: SessionTab) = _tabs.update { it - tab }
}
