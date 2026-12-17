package io.github.danielperezmartinez.titanssh.terminal

import android.content.ContentProvider
import android.content.ContentValues
import android.content.Context
import android.database.Cursor
import android.database.MatrixCursor
import android.net.Uri
import android.os.ParcelFileDescriptor
import android.provider.OpenableColumns
import java.io.File
import java.io.FileNotFoundException

/**
 * Gives the last image copied on a host to the app it is pasted in. Not
 * exported: Android's clipboard lets the pasting app read that one address.
 * Only the last image is kept, in the cache.
 */
class ClipboardImageProvider : ContentProvider() {

    override fun onCreate(): Boolean = true

    override fun getType(uri: Uri): String = "image/png"

    override fun openFile(uri: Uri, mode: String): ParcelFileDescriptor {
        if (mode != "r") throw SecurityException("read only")
        return ParcelFileDescriptor.open(file(uri) ?: throw FileNotFoundException(), ParcelFileDescriptor.MODE_READ_ONLY)
    }

    override fun query(uri: Uri, projection: Array<out String>?, selection: String?, selectionArgs: Array<out String>?, sortOrder: String?): Cursor? {
        val file = file(uri) ?: return null
        val columns = (projection ?: arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE))
            .filter { it == OpenableColumns.DISPLAY_NAME || it == OpenableColumns.SIZE }
        return MatrixCursor(columns.toTypedArray()).apply {
            addRow(columns.map { if (it == OpenableColumns.SIZE) file.length() else file.name })
        }
    }

    /** The image [uri] names, only if it is the one kept. */
    private fun file(uri: Uri): File? {
        val context = context ?: return null
        return folder(context).listFiles()?.firstOrNull { it.name == uri.lastPathSegment }
    }

    override fun insert(uri: Uri, values: ContentValues?): Uri? = null

    override fun delete(uri: Uri, selection: String?, selectionArgs: Array<out String>?): Int = 0

    override fun update(uri: Uri, values: ContentValues?, selection: String?, selectionArgs: Array<out String>?): Int = 0

    companion object {
        private fun folder(context: Context) = File(context.cacheDir, "clipboard")

        /** Keeps [png], and no image before it, and returns its address. */
        internal fun save(context: Context, png: ByteArray): Uri {
            val folder = folder(context)
            folder.deleteRecursively()
            folder.mkdirs()
            // A name of its own: an app that showed the last one would not read this one.
            val file = File(folder, "titan-${System.currentTimeMillis()}.png")
            file.writeBytes(png)
            return Uri.parse("content://${context.packageName}.clipboard/${file.name}")
        }
    }
}
