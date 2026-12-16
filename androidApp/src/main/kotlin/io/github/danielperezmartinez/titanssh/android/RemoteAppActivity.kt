package io.github.danielperezmartinez.titanssh.android

import android.app.Activity
import android.app.ActivityManager
import android.content.Intent
import android.graphics.Color
import android.os.Bundle
import android.view.WindowManager
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.addCallback
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.lifecycle.lifecycleScope
import io.github.danielperezmartinez.titanssh.ScreenCapturePolicy
import io.github.danielperezmartinez.titanssh.config.ConfigController
import io.github.danielperezmartinez.titanssh.terminal.OpenAppRequest
import io.github.danielperezmartinez.titanssh.terminal.RemoteAppsHub
import io.github.danielperezmartinez.titanssh.terminal.SessionTab
import io.github.danielperezmartinez.titanssh.terminal.TabPhase
import io.github.danielperezmartinez.titanssh.terminal.belongs
import io.github.danielperezmartinez.titanssh.terminal.windowsOf
import io.github.danielperezmartinez.titanssh.ui.AppActivities
import io.github.danielperezmartinez.titanssh.ui.RemoteAppContract
import io.github.danielperezmartinez.titanssh.ui.RemoteAppIcons
import io.github.danielperezmartinez.titanssh.ui.RemoteAppScreen
import io.github.danielperezmartinez.titanssh.ui.leaveRemoteWindow
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * One window of a remote app (ADR-0035), as a document: it has its own entry
 * in recents, with the window's title and the app's icon. The connection is
 * the tab's, in the app's main activity; if that is gone (Android ended the
 * process, or the user closed titan-ssh in recents), this asks for the app again
 * through [OpenRemoteAppActivity] and leaves.
 */
class RemoteAppActivity : ComponentActivity() {
    private var leaving: Job? = null

    override fun onCreate(savedInstanceState: Bundle?) {
        AppActivities.install(application)
        enableEdgeToEdge(
            statusBarStyle = SystemBarStyle.dark(Color.TRANSPARENT),
            navigationBarStyle = SystemBarStyle.dark(Color.TRANSPARENT),
        )
        super.onCreate(savedInstanceState)
        // As in MainActivity: out of screenshots and recents until the config allows it.
        window.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        // Back leaves the app where it is, as leaving any app does.
        onBackPressedDispatcher.addCallback(this) { moveTaskToBack(true) }
        val tabId = intent.getStringExtra(RemoteAppContract.EXTRA_TAB)
        val key = intent.getLongExtra(RemoteAppContract.EXTRA_WINDOW, 0L)
        setContent {
            val tabs by RemoteAppsHub.tabs.collectAsState()
            val tab = tabs.firstOrNull { it.id == tabId }
            val controller = RemoteAppsHub.controller
            if (tab != null && controller != null) Content(tab, key, controller) else LaunchedEffect(Unit) { tabGone() }
        }
    }

    override fun onStart() {
        super.onStart()
        leaving?.cancel()
    }

    override fun onStop() {
        super.onStop()
        // A moment, so going to another app and back does not move the window twice.
        leaving = lifecycleScope.launch {
            delay(LEAVE_MILLIS)
            leaveWindow()
        }
    }

    override fun onDestroy() {
        super.onDestroy()
        if (isFinishing) leaveWindow()
    }

    /** The window goes back to its place on the host: nobody looks at it here. */
    private fun leaveWindow() {
        val tab = RemoteAppsHub.tabs.value.firstOrNull { it.id == intent.getStringExtra(RemoteAppContract.EXTRA_TAB) }
        tab?.leaveRemoteWindow(intent.getLongExtra(RemoteAppContract.EXTRA_WINDOW, 0L))
    }

    @Composable
    private fun Content(tab: SessionTab, key: Long, controller: ConfigController) {
        val apps = tab.remoteApps ?: return
        val config by controller.state.collectAsState()
        ScreenCapturePolicy(config.settings.allowScreenCapture)
        val windows by apps.windows.collectAsState()
        val catalog by apps.catalog.collectAsState()
        val w = windows.firstOrNull { it.key == key }
        LaunchedEffect(w?.title, catalog) {
            if (w == null) return@LaunchedEffect
            val entry = catalog?.firstOrNull { apps.belongs(it.id, w.appId) }
            val name = entry?.name ?: w.appId
            @Suppress("DEPRECATION") // The builder that replaces it takes no bitmap.
            setTaskDescription(ActivityManager.TaskDescription(w.title.ifBlank { name }, RemoteAppIcons.plain(entry, name)))
        }
        RemoteAppScreen(
            tab = tab,
            key = key,
            controller = controller,
            onGone = ::finishAndRemoveTask,
            onMinimize = { moveTaskToBack(true) },
            onOpen = { startActivity(RemoteAppContract.window(this, tab, it)) },
        )
    }

    /** The tab closed: with the app still up the user closed it; without it, the app opens again. */
    private fun tabGone() {
        val session = intent.getStringExtra(RemoteAppContract.EXTRA_SESSION)
        val app = intent.getStringExtra(RemoteAppContract.EXTRA_APP)
        if (RemoteAppsHub.controller == null && session != null && app != null) {
            startActivity(RemoteAppContract.open(this, session, app))
        }
        finishAndRemoveTask()
    }

    private companion object {
        const val LEAVE_MILLIS = 5_000L
    }
}

/**
 * What a launcher shortcut opens (ADR-0035); it shows nothing. The window goes
 * to the front if the app has it, and otherwise the main activity connects and
 * opens it. The shortcut cannot open the main activity itself: the launcher
 * would clear its task, and the open sessions with it.
 */
class OpenRemoteAppActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        AppActivities.install(application)
        super.onCreate(savedInstanceState)
        val session = intent.getStringExtra(RemoteAppContract.EXTRA_SESSION)
        val app = intent.getStringExtra(RemoteAppContract.EXTRA_APP)
        if (session != null && app != null) open(session, app)
        finish()
    }

    private fun open(session: String, app: String) {
        val tab = RemoteAppsHub.tabs.value.firstOrNull { it.resolved.session.id == session }
        val lost = tab?.status?.value?.phase.let { it == TabPhase.FAILED || it == TabPhase.DISCONNECTED }
        val window = tab?.remoteApps?.windowsOf(app)?.lastOrNull()
        if (tab != null && window != null && !lost) {
            startActivity(RemoteAppContract.window(this, tab, window))
            return
        }
        RemoteAppsHub.requests.trySend(OpenAppRequest(session, app))
        // The main activity there is, never a second one: it has the sessions.
        val main = Intent(this, MainActivity::class.java).setAction(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER)
        startActivity(main.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP))
    }
}
