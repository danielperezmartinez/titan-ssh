package io.github.danielperezmartinez.titanssh.ui

import android.app.ActivityManager
import android.content.Context
import android.content.Intent
import android.content.pm.ShortcutInfo
import android.content.pm.ShortcutManager
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.RectF
import android.graphics.drawable.Icon
import android.net.Uri
import android.util.Base64
import android.widget.Toast
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.platform.LocalContext
import com.caverock.androidsvg.SVG
import io.github.danielperezmartinez.titanssh.config.PublishedApp
import io.github.danielperezmartinez.titanssh.terminal.RemoteAppWindow
import io.github.danielperezmartinez.titanssh.terminal.RemoteAppsHub
import io.github.danielperezmartinez.titanssh.terminal.RemoteCatalogApp
import io.github.danielperezmartinez.titanssh.terminal.SessionTab

/**
 * The intents between the shared code and the app module's activities for
 * remote apps (ADR-0035), started by class name from here.
 */
object RemoteAppContract {
    private const val SCHEME = "titan-app"
    private const val PACKAGE = "io.github.danielperezmartinez.titanssh.android"
    private const val WINDOW_ACTIVITY = "$PACKAGE.RemoteAppActivity"
    private const val OPEN_ACTIVITY = "$PACKAGE.OpenRemoteAppActivity"

    const val EXTRA_TAB = "tab"
    const val EXTRA_WINDOW = "window"
    const val EXTRA_SESSION = "session"
    const val EXTRA_APP = "app"

    /** Shows [window] of [tab]: its data is the window's own, so each has one task in recents. */
    fun window(context: Context, tab: SessionTab, window: RemoteAppWindow): Intent = Intent(Intent.ACTION_VIEW)
        .setClassName(context.packageName, WINDOW_ACTIVITY)
        .setData(
            Uri.Builder().scheme(SCHEME).authority(tab.id).appendPath(window.key.toString())
                .appendQueryParameter(EXTRA_SESSION, tab.resolved.session.id)
                .appendQueryParameter(EXTRA_APP, window.appId)
                .build(),
        )
        .putExtra(EXTRA_TAB, tab.id)
        .putExtra(EXTRA_WINDOW, window.key)
        .putExtra(EXTRA_SESSION, tab.resolved.session.id)
        .putExtra(EXTRA_APP, window.appId)

    /**
     * Takes out of recents the windows of the same app whose tab is gone: they
     * stay there when Android ends the process, and this one replaces them.
     * Those of other apps stay, as they still bring their app back.
     */
    fun dropStale(context: Context, tab: SessionTab, window: RemoteAppWindow) {
        val alive = RemoteAppsHub.tabs.value.mapTo(mutableSetOf(tab.id)) { it.id }
        val tasks = context.getSystemService(ActivityManager::class.java)?.appTasks ?: return
        for (task in tasks) runCatching {
            val data = task.taskInfo?.baseIntent?.data?.takeIf { it.scheme == SCHEME } ?: return@runCatching
            val same = data.getQueryParameter(EXTRA_SESSION) == tab.resolved.session.id &&
                data.getQueryParameter(EXTRA_APP) == window.appId
            if (same && data.authority !in alive) task.finishAndRemoveTask()
        }
    }

    /** Opens app [appId] of the saved session [sessionId], connecting if needed. */
    fun open(context: Context, sessionId: String, appId: String): Intent = Intent(Intent.ACTION_VIEW)
        .setClassName(context.packageName, OPEN_ACTIVITY)
        .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        .putExtra(EXTRA_SESSION, sessionId)
        .putExtra(EXTRA_APP, appId)
}

@Composable
actual fun remoteAppOpener(): RemoteAppOpener? {
    val context = LocalContext.current
    return remember(context) { AndroidRemoteAppOpener(context) }
}

private class AndroidRemoteAppOpener(private val context: Context) : RemoteAppOpener {
    override fun open(tab: SessionTab, window: RemoteAppWindow) {
        RemoteAppContract.dropStale(context, tab, window)
        context.startActivity(RemoteAppContract.window(context, tab, window))
    }

    override fun pin(tab: SessionTab, app: PublishedApp, entry: RemoteCatalogApp?) {
        val shortcuts = context.getSystemService(ShortcutManager::class.java)
        if (shortcuts == null || !shortcuts.isRequestPinShortcutSupported) {
            Toast.makeText(context, "Este inicio no admite accesos directos", Toast.LENGTH_LONG).show()
            return
        }
        val sessionId = tab.resolved.session.id
        shortcuts.requestPinShortcut(
            ShortcutInfo.Builder(context, "app:$sessionId:${app.id}")
                .setShortLabel(app.name.ifBlank { app.id })
                .setIcon(Icon.createWithAdaptiveBitmap(RemoteAppIcons.adaptive(entry, app.name)))
                .setIntent(RemoteAppContract.open(context, sessionId, app.id))
                .build(),
            null,
        )
    }

    override fun sessionGone() =
        Toast.makeText(context, "La sesión de este acceso directo ya no existe", Toast.LENGTH_LONG).show()
}

/** The icons the destination's catalog has for its apps, as bitmaps; a letter for an app without one. */
object RemoteAppIcons {
    private const val ICON = 192

    /** An adaptive icon shows the middle two thirds of its bitmap for sure. */
    private const val ADAPTIVE = 432
    private const val ADAPTIVE_ICON = 232
    private const val MAX_SOURCE = 1024
    private val BACKGROUND = Color.rgb(0x20, 0x1D, 0x1D)

    fun plain(app: RemoteCatalogApp?, name: String): Bitmap = draw(app, ICON) ?: letter(name, ICON)

    fun adaptive(app: RemoteCatalogApp?, name: String): Bitmap {
        val out = Bitmap.createBitmap(ADAPTIVE, ADAPTIVE, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(out)
        canvas.drawColor(BACKGROUND)
        val icon = draw(app, ADAPTIVE_ICON) ?: letter(name, ADAPTIVE_ICON)
        val at = (ADAPTIVE - ADAPTIVE_ICON) / 2f
        canvas.drawBitmap(icon, at, at, null)
        return out
    }

    /** [app]'s icon at [side]×[side], or null when it has none or it cannot be read: it comes from the destination. */
    private fun draw(app: RemoteCatalogApp?, side: Int): Bitmap? = runCatching {
        val data = Base64.decode(app?.icon ?: return null, Base64.DEFAULT)
        val out = Bitmap.createBitmap(side, side, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(out)
        val box = RectF(0f, 0f, side.toFloat(), side.toFloat())
        if (app.iconType == "svg") {
            SVG.setInternalEntitiesEnabled(false)
            val svg = SVG.getFromInputStream(data.inputStream())
            if (svg.documentViewBox == null && svg.documentWidth > 0f && svg.documentHeight > 0f) {
                svg.setDocumentViewBox(0f, 0f, svg.documentWidth, svg.documentHeight)
            }
            svg.setDocumentWidth("100%")
            svg.setDocumentHeight("100%")
            svg.renderToCanvas(canvas, box)
        } else {
            val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
            BitmapFactory.decodeByteArray(data, 0, data.size, bounds)
            if (bounds.outWidth !in 1..MAX_SOURCE || bounds.outHeight !in 1..MAX_SOURCE) return null
            val source = BitmapFactory.decodeByteArray(data, 0, data.size) ?: return null
            canvas.drawBitmap(source, null, box, Paint(Paint.FILTER_BITMAP_FLAG))
        }
        out
    }.getOrNull()

    private fun letter(name: String, side: Int): Bitmap {
        val out = Bitmap.createBitmap(side, side, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(out)
        canvas.drawColor(BACKGROUND)
        val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = Color.WHITE
            textSize = side * 0.6f
            textAlign = Paint.Align.CENTER
        }
        val middle = side / 2f - (paint.ascent() + paint.descent()) / 2f
        canvas.drawText(name.trim().take(1).uppercase().ifEmpty { "?" }, side / 2f, middle, paint)
        return out
    }
}
