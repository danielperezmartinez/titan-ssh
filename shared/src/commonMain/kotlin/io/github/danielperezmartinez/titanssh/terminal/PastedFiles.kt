package io.github.danielperezmartinez.titanssh.terminal

import io.github.danielperezmartinez.titanssh.AppChannel
import io.github.danielperezmartinez.titanssh.formatLocalStamp
import io.github.danielperezmartinez.titanssh.sftp.SftpPaths
import io.github.danielperezmartinez.titanssh.sftp.UploadReader
import io.github.danielperezmartinez.titanssh.sftp.UploadSource
import io.github.danielperezmartinez.titanssh.sftp.safeFileName
import io.github.danielperezmartinez.titanssh.ssh.SftpEntry
import io.github.danielperezmartinez.titanssh.ssh.SshSession
import io.github.danielperezmartinez.titanssh.ssh.SshSftp
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.IO
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import kotlin.random.Random
import kotlin.time.Clock
import kotlin.time.Instant

/**
 * Where pasted files go on a destination and how their paths are written
 * ([[Pegar imágenes en la terminal y en el explorador SFTP]], ADR-0038): a
 * folder of the user's own, `~/.cache/<app>/paste` on Unix and
 * `%LOCALAPPDATA%\<app>\paste` on Windows, whose files older than a day go
 * at the next paste.
 */
object PasteTarget {
    /** How long a pasted file stays, in seconds: long enough for the command it was pasted into to read it. */
    const val KEEP_SECONDS = 24 * 3600L

    private val WINDOWS_DRIVE = Regex("^/[A-Za-z]:")

    /** Whether [home], as SFTP gives it (`canonicalize(".")`), is on Windows (`/C:/Users/u`). */
    fun isWindows(home: String): Boolean = WINDOWS_DRIVE.containsMatchIn(home)

    /** The folder for pasted files under [home], for the app [app] (the canary keeps its own). */
    fun folder(home: String, app: String = AppChannel.appName): String =
        if (isWindows(home)) SftpPaths.join(home, "AppData/Local/$app/paste")
        else SftpPaths.join(home, ".cache/$app/paste")

    /** [sftpPath] as the destination's own programs write it: `/C:/Users/u/x.png` → `C:\Users\u\x.png`. */
    fun nativePath(sftpPath: String): String =
        if (WINDOWS_DRIVE.containsMatchIn(sftpPath)) sftpPath.substring(1).replace('/', '\\') else sftpPath

    /**
     * [path] (native) quoted for the line only when it needs it: in single
     * quotes on Unix, in double quotes on Windows. A bare path is what Claude
     * Code and Codex recognise best, and the folder rarely needs quotes.
     */
    fun quoted(path: String, windows: Boolean): String = when {
        windows -> if (path.any { it == ' ' || it in "&()[]{}^=;!'+,`~%" }) "\"$path\"" else path
        path.all { it.isLetterOrDigit() || it in "/._-+:@,=%~" } -> path
        else -> "'" + path.replace("'", "'\\''") + "'"
    }

    /** The name of a pasted file: when it came (local time), a few random letters so two never meet, and [original] if it had one. */
    fun fileName(at: Instant, original: String?, random: Random = Random): String {
        val stamp = formatLocalStamp(at.toEpochMilliseconds(), "yyyyMMdd-HHmmss")
        val tag = (1..4).map { "abcdefghijklmnopqrstuvwxyz0123456789"[random.nextInt(36)] }.joinToString("")
        val tail = original?.let { safeFileName(it).replace(' ', '_') } ?: "image.png"
        return "$stamp-$tag-$tail"
    }

    /** The files of [entries] older than [KEEP_SECONDS] before [now] (the server's clock, seconds). */
    fun stale(entries: List<SftpEntry>, now: Long): List<SftpEntry> =
        entries.filter { it.kind == SftpEntry.Kind.FILE && (it.modifiedEpochSeconds ?: now) < now - KEEP_SECONDS }
}

/** What pasting in a terminal takes from this device's clipboard. */
sealed interface ClipboardPaste {
    class Text(val text: String) : ClipboardPaste
    class Image(val png: ByteArray) : ClipboardPaste
    data object Nothing : ClipboardPaste

    /** An image over the limits of ADR-0038. */
    data object TooBig : ClipboardPaste
}

/** What a paste takes from this device's clipboard now: its image when [pastesImage] says so, else its text. */
suspend fun readClipboardPaste(local: () -> LocalClipboard = ::createLocalClipboard): ClipboardPaste =
    withContext(Dispatchers.IO) {
        val clipboard = runCatching { local() }.getOrNull() ?: return@withContext ClipboardPaste.Nothing
        val state = runCatching { clipboard.state() }.getOrNull()
        val text = runCatching { clipboard.read() }.getOrNull()
        if (state != null && pastesImage(state.kinds, text)) {
            when (val image = runCatching { clipboard.readImage() }.getOrDefault(ClipImage.None)) {
                is ClipImage.Png -> return@withContext ClipboardPaste.Image(image.bytes)
                ClipImage.TooBig -> return@withContext ClipboardPaste.TooBig
                ClipImage.None -> if (state.kinds and AppsCodec.CLIP_TEXT == 0) return@withContext ClipboardPaste.Nothing
            }
        }
        text?.takeIf { it.isNotEmpty() }?.let { ClipboardPaste.Text(it) } ?: ClipboardPaste.Nothing
    }

/**
 * Whether a paste of a clipboard that holds [kinds] (`AppsCodec.CLIP_*`) and
 * [text] takes the image: when there is no text, or the text only names the
 * image file copied (some file managers give its path or address as text too).
 * A copy with real text and a picture of it (a table, say) pastes the text.
 */
fun pastesImage(kinds: Int, text: String?): Boolean {
    if (kinds and AppsCodec.CLIP_IMAGE == 0) return false
    val t = text?.trim().orEmpty()
    if (t.isEmpty() || kinds and AppsCodec.CLIP_TEXT == 0) return true
    if ('\n' in t) return false
    val name = t.substringAfterLast('/').substringAfterLast('\\').lowercase()
    val looksLikeFile = t.startsWith("file:") || t.startsWith("/") || t.startsWith("content:") || Regex("^[A-Za-z]:\\\\").containsMatchIn(t)
    return looksLikeFile && IMAGE_EXTENSIONS.any { name.endsWith(".$it") }
}

private val IMAGE_EXTENSIONS = listOf("png", "jpg", "jpeg", "gif", "bmp", "webp")

/** The line over a terminal while it pastes files, or why it could not. */
data class PasteNotice(val text: String, val error: Boolean, val busy: Boolean = false)

/** An in-memory file to upload: an image from the clipboard, say. */
class BytesUploadSource(override val name: String, private val bytes: ByteArray) : UploadSource {
    override val size: Long get() = bytes.size.toLong()

    override fun open(offset: Long): UploadReader = object : UploadReader {
        private var at = offset.toInt().coerceIn(0, bytes.size)

        override fun read(buffer: ByteArray): Int {
            if (at >= bytes.size) return -1
            val n = minOf(buffer.size, bytes.size - at)
            bytes.copyInto(buffer, 0, at, at + n)
            at += n
            return n
        }

        override fun close() = Unit
    }
}

/**
 * Pasting files in a terminal tab: each goes by SFTP over the tab's own
 * connection to [PasteTarget.folder], and its path is written on the line as
 * a bracketed paste, without Enter, for Claude Code, Codex or any command to
 * take. Without a connection or SFTP, [notice] says so and nothing is written.
 * Nothing here logs what is pasted.
 */
class TerminalPaste(
    private val connection: StateFlow<SshSession?>,
    private val write: suspend (ByteArray) -> Unit,
    private val bracketed: () -> Boolean,
    private val clock: Clock = Clock.System,
    private val local: () -> LocalClipboard = ::createLocalClipboard,
) {
    private val _notice = MutableStateFlow<PasteNotice?>(null)

    /** What the user should know about the last paste of files, while it matters. */
    val notice: StateFlow<PasteNotice?> = _notice.asStateFlow()

    /** One paste at a time, so their paths come out in order. */
    private val pasting = Mutex()

    fun dismiss() {
        _notice.value = null
    }

    /** Tells the user [text], as an error. */
    fun fail(text: String) {
        _notice.value = PasteNotice(text, error = true)
    }

    /** What a paste takes from the clipboard now ([readClipboardPaste]); an image too big says so in [notice]. */
    suspend fun readClipboard(): ClipboardPaste = when (val pasted = readClipboardPaste(local)) {
        ClipboardPaste.TooBig -> {
            fail("La imagen copiada es demasiado grande para pegarla (máximo 32 MB en PNG).")
            ClipboardPaste.Nothing
        }
        else -> pasted
    }

    /** Uploads the image [png] and writes its path; returns it (native), or null if it could not. */
    suspend fun image(png: ByteArray): String? =
        files(listOf(BytesUploadSource("image.png", png)), image = true)?.single()

    /**
     * Uploads [files] and writes their paths on the line, one bracketed paste
     * each with a space between; returns the paths (native), or null if it
     * could not, with [notice] saying why.
     */
    suspend fun files(files: List<UploadSource>): List<String>? = files(files, image = false)

    private suspend fun files(files: List<UploadSource>, image: Boolean): List<String>? {
        if (files.isEmpty()) return emptyList()
        return pasting.withLock {
            val what = if (image) "la imagen" else if (files.size == 1) "el archivo" else "los archivos"
            val session = connection.value ?: run {
                fail("La sesión no está conectada: no se puede pegar $what.")
                return@withLock null
            }
            _notice.value = PasteNotice("Subiendo ${what} al destino…", error = false, busy = true)
            val sftp = try {
                withTimeoutOrNull(OPEN_TIMEOUT_MILLIS) { session.openSftp() }
            } catch (e: CancellationException) {
                _notice.value = null
                throw e
            } catch (_: Exception) {
                null
            }
            if (sftp == null) {
                fail("No se puede pegar $what: el destino no ofrece SFTP (subsistema sftp desactivado en su sshd) o no responde.")
                return@withLock null
            }
            try {
                val (windows, paths) = upload(sftp, files, image)
                _notice.value = null
                paths.forEachIndexed { i, path ->
                    if (i > 0) write(" ".encodeToByteArray())
                    write(TerminalKeys.paste(PasteTarget.quoted(path, windows), bracketed()))
                }
                paths
            } catch (e: CancellationException) {
                _notice.value = null
                throw e
            } catch (e: Exception) {
                fail("No se pudo subir $what al destino: ${e.message?.takeIf { it.isNotBlank() } ?: "error desconocido"}")
                null
            } finally {
                runCatching { sftp.close() }
            }
        }
    }

    /** Puts [files] in the paste folder; returns whether it is Windows and their native paths. */
    private suspend fun upload(sftp: SshSftp, files: List<UploadSource>, image: Boolean): Pair<Boolean, List<String>> {
        val home = sftp.canonicalize(".")
        val windows = PasteTarget.isWindows(home)
        val folder = PasteTarget.folder(home)
        sftp.mkdirs(folder)
        // Only the user: on Windows the profile's own permissions already see to it.
        if (!windows) {
            runCatching { sftp.chmod(SftpPaths.parent(folder)!!, PRIVATE_FOLDER) }
            sftp.chmod(folder, PRIVATE_FOLDER)
        }
        val now = clock.now()
        val paths = files.map { source ->
            val path = SftpPaths.join(folder, PasteTarget.fileName(now, if (image) null else source.name))
            send(sftp, source, path)
            if (!windows) runCatching { sftp.chmod(path, PRIVATE_FILE) }
            path
        }
        forgetOld(sftp, folder, paths.last())
        return windows to paths.map(PasteTarget::nativePath)
    }

    private suspend fun send(sftp: SshSftp, source: UploadSource, path: String) {
        val reader = withContext(Dispatchers.IO) { source.open(0) }
        try {
            sftp.writeFrom(path, 0) { buffer -> withContext(Dispatchers.IO) { reader.read(buffer) } }
        } finally {
            withContext(Dispatchers.IO) { reader.close() }
        }
    }

    /** Removes the files pasted more than a day ago, by the server's clock ([newest] was just written). */
    private suspend fun forgetOld(sftp: SshSftp, folder: String, newest: String) {
        runCatching {
            val now = sftp.stat(newest)?.modifiedEpochSeconds ?: return
            PasteTarget.stale(sftp.listEntries(folder), now).forEach { runCatching { sftp.remove(it.path) } }
        }
    }

    private companion object {
        const val OPEN_TIMEOUT_MILLIS = 20_000L
        const val PRIVATE_FOLDER = 0x1C0 // 0700
        const val PRIVATE_FILE = 0x180 // 0600
    }
}

/** Uploads [files] to this terminal tab's destination and writes their paths ([TerminalPaste.files]). */
suspend fun SessionTab.pasteFiles(files: List<UploadSource>): List<String>? = paste.files(files)

/** Uploads the image [png] to this terminal tab's destination and writes its path ([TerminalPaste.image]). */
suspend fun SessionTab.pasteImage(png: ByteArray): String? = paste.image(png)
