package io.github.danielperezmartinez.titanssh.terminal

import io.github.danielperezmartinez.titanssh.config.ConfigController
import io.github.danielperezmartinez.titanssh.config.PublishedApp
import kotlinx.coroutines.Job
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.withTimeoutOrNull
import kotlin.concurrent.Volatile

/** Asks the app to open [appId] of the saved session [sessionId], connecting first if it has to (ADR-0035). */
data class OpenAppRequest(val sessionId: String, val appId: String)

/**
 * The open remote apps tabs (ADR-0034), for whoever shows their windows
 * outside the tab's pane: the desktop app's windows, and on Android the
 * activity each window has (ADR-0035), which shares the process with the app's
 * main one but not its composition.
 */
object RemoteAppsHub {
    private val _tabs = MutableStateFlow<List<SessionTab>>(emptyList())
    val tabs: StateFlow<List<SessionTab>> = _tabs.asStateFlow()

    /** The running app's configuration, null while its UI is not up. */
    @Volatile
    var controller: ConfigController? = null

    /** What a launcher shortcut, or a window left from an earlier run, asks to open; the app's UI serves it. */
    val requests = Channel<OpenAppRequest>(Channel.CONFLATED)

    internal fun add(tab: SessionTab, owner: Job?) {
        _tabs.update { if (tab in it) it else it + tab }
        // The UI that owned the tab went away without closing it.
        owner?.invokeOnCompletion { remove(tab) }
    }

    internal fun remove(tab: SessionTab) = _tabs.update { it - tab }
}

/**
 * Keeps the windows of the published app [id] off the host's monitors, or not
 * (ADR-0037), from now on and in the saved session.
 */
fun SessionTab.hideOnHost(id: String, hidden: Boolean) {
    remoteApps?.forgetShownOnHost()
    fun List<PublishedApp>.changed() = map { if (it.id == id) it.copy(hidden = hidden) else it }
    publishApps(publishedApps.value.changed())
    val controller = RemoteAppsHub.controller ?: return
    val saved = controller.state.value.sessions.firstOrNull { it.id == resolved.session.id } ?: return
    val apps = saved.apps.copy(apps = saved.apps.apps.changed())
    if (apps != saved.apps) controller.upsertSession(saved.copy(apps = apps))
}

/**
 * The key of a remote window: hides its app ([windowAppId]) on the host, or
 * shows it. If the host's own key has the windows on its monitors, it hides them again.
 */
fun SessionTab.toggleHiddenOnHost(windowAppId: String) {
    val apps = remoteApps ?: return
    val app = publishedApps.value.firstOrNull { apps.belongs(it.id, windowAppId) } ?: return
    hideOnHost(app.id, if (apps.shownOnHost.value) true else !app.hidden)
}

/** The windows of app [id] that stand on their own (no dialogs) and have an image to show. */
fun RemoteApps.windowsOf(id: String): List<RemoteAppWindow> =
    windows.value.filter { it.parentKey == null && it.surface != null && belongs(id, it.appId) }

/** Whether a window of [windowAppId] belongs to app [id], as the agent matches them (by id or WM class). */
fun RemoteApps.belongs(id: String, windowAppId: String): Boolean = appMatches(id, catalog.value, windowAppId)

internal fun appMatches(id: String, catalog: List<RemoteCatalogApp>?, windowAppId: String): Boolean {
    if (windowAppId.equals(id, ignoreCase = true)) return true
    val wmClass = catalog?.firstOrNull { it.id == id }?.wmClass ?: return false
    return windowAppId.equals(wmClass, ignoreCase = true)
}

/**
 * The dialog on top of window [key], or the window itself: the last one opened
 * among those that hang from it, however deep.
 */
fun List<RemoteAppWindow>.topOf(key: Long): RemoteAppWindow? {
    var top = firstOrNull { it.key == key } ?: return null
    while (true) {
        top = lastOrNull { it.parentKey == top.key && it.surface != null } ?: return top
    }
}

/**
 * A window of app [id] in this tab: the one it has, or the one it opens when
 * launched. With [another], always launches and waits for a new one, so an app
 * that only keeps one window gives null. Null too when the tab does not
 * connect or the app opens nothing in time.
 */
suspend fun SessionTab.openAppWindow(id: String, another: Boolean = false): RemoteAppWindow? {
    val apps = remoteApps ?: return null
    val connected = withTimeoutOrNull(CONNECT_MILLIS) {
        status.first { it.phase == TabPhase.CONNECTED || it.phase == TabPhase.FAILED }.phase == TabPhase.CONNECTED
    } ?: false
    if (!connected) return null
    val known = if (another) apps.windowsOf(id).map { it.key }.toSet() else emptySet()
    suspend fun appears(millis: Long): RemoteAppWindow? = withTimeoutOrNull(millis) {
        combine(apps.windows, apps.catalog) { _, _ -> apps.windowsOf(id).lastOrNull { it.key !in known && !it.stale } }
            .first { it != null }
    }
    // The windows it already has arrive right after connecting.
    if (!another) appears(KNOWN_WINDOW_MILLIS)?.let { return it }
    sendInput(AppsFrame.Launch(id))
    return appears(LAUNCH_MILLIS)
}

private const val CONNECT_MILLIS = 60_000L
private const val KNOWN_WINDOW_MILLIS = 2_500L
private const val LAUNCH_MILLIS = 20_000L
