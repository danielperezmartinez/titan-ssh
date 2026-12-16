package io.github.danielperezmartinez.titanssh.terminal

import java.awt.Toolkit
import java.awt.datatransfer.DataFlavor
import java.awt.datatransfer.StringSelection
import java.security.MessageDigest

/** The desktop's clipboard. The system does not number the copies: the text itself is the stamp. */
private object DesktopClipboard : LocalClipboard {
    /** The last text a session wrote (its digest) and which one. */
    @Volatile
    private var written: ClipState? = null

    override fun state(): ClipState? {
        val stamp = digest(read() ?: return null)
        return ClipState(stamp, written?.takeIf { it.stamp == stamp }?.origin)
    }

    override fun read(): String? = patiently {
        val clipboard = Toolkit.getDefaultToolkit().systemClipboard
        if (!clipboard.isDataFlavorAvailable(DataFlavor.stringFlavor)) return@patiently null
        (clipboard.getData(DataFlavor.stringFlavor) as? String)?.takeIf { it.isNotEmpty() }
    }

    override fun write(text: String, origin: String) {
        written = ClipState(digest(text), origin)
        patiently { Toolkit.getDefaultToolkit().systemClipboard.setContents(StringSelection(text), null) }
    }

    private fun digest(text: String): String =
        MessageDigest.getInstance("SHA-256").digest(text.encodeToByteArray()).joinToString("") { "%02x".format(it) }

    /** On Windows the clipboard is one app's at a time, and busy for a moment now and then. */
    private fun <T> patiently(block: () -> T): T {
        repeat(BUSY_RETRIES) {
            try {
                return block()
            } catch (_: IllegalStateException) {
                Thread.sleep(BUSY_MILLIS)
            }
        }
        return block()
    }

    private const val BUSY_RETRIES = 5
    private const val BUSY_MILLIS = 20L
}

actual fun createLocalClipboard(): LocalClipboard = DesktopClipboard
