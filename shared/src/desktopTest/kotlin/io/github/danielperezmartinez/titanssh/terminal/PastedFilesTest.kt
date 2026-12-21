package io.github.danielperezmartinez.titanssh.terminal

import io.github.danielperezmartinez.titanssh.sftp.pastedImageName
import io.github.danielperezmartinez.titanssh.ssh.SftpEntry
import io.github.danielperezmartinez.titanssh.ssh.SshConnectionState
import io.github.danielperezmartinez.titanssh.ssh.SshSession
import io.github.danielperezmartinez.titanssh.ssh.SshSftp
import io.github.danielperezmartinez.titanssh.ssh.SshShell
import java.io.ByteArrayOutputStream
import kotlin.random.Random
import kotlin.test.Test
import kotlin.test.assertContentEquals
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlin.time.Clock
import kotlin.time.Instant
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.runBlocking

class PastedFilesTest {

    @Test
    fun the_folder_is_the_users_cache_on_unix_and_local_app_data_on_windows() {
        assertEquals("/home/u/.cache/titan-ssh/paste", PasteTarget.folder("/home/u", "titan-ssh"))
        assertEquals("/C:/Users/u/AppData/Local/titan-ssh-canary/paste", PasteTarget.folder("/C:/Users/u", "titan-ssh-canary"))
        assertTrue(PasteTarget.isWindows("/C:/Users/u"))
        assertFalse(PasteTarget.isWindows("/home/u"))
    }

    @Test
    fun paths_are_written_the_way_the_destination_does() {
        assertEquals("C:\\Users\\u\\x.png", PasteTarget.nativePath("/C:/Users/u/x.png"))
        assertEquals("/home/u/x.png", PasteTarget.nativePath("/home/u/x.png"))
        assertEquals("/home/u/.cache/titan-ssh/paste/20261218-103015-ab12-image.png", PasteTarget.quoted("/home/u/.cache/titan-ssh/paste/20261218-103015-ab12-image.png", false))
        assertEquals("'/home/a b/it'\\''s.png'", PasteTarget.quoted("/home/a b/it's.png", false))
        assertEquals("C:\\Users\\u\\x.png", PasteTarget.quoted("C:\\Users\\u\\x.png", true))
        assertEquals("\"C:\\Users\\Ana Gil\\x.png\"", PasteTarget.quoted("C:\\Users\\Ana Gil\\x.png", true))
    }

    @Test
    fun names_carry_the_time_a_random_tag_and_the_original_name() {
        val at = Instant.parse("2026-12-18T10:30:15.123Z")
        val zone = java.util.TimeZone.getDefault()
        java.util.TimeZone.setDefault(java.util.TimeZone.getTimeZone("Europe/Madrid"))
        try {
            val name = PasteTarget.fileName(at, null, Random(1))
            assertTrue(Regex("^20261218-113015-[a-z0-9]{4}-image\\.png$").matches(name), name)
            assertTrue(PasteTarget.fileName(at, "mi informe: v2.pdf", Random(1)).endsWith("-mi_informe__v2.pdf"))
            assertEquals("imagen-2026-12-18-113015.png", pastedImageName(at))
        } finally {
            java.util.TimeZone.setDefault(zone)
        }
    }

    @Test
    fun files_older_than_a_day_are_stale() {
        val now = 10_000_000L
        fun file(name: String, age: Long?) = SftpEntry(name, "/p/$name", SftpEntry.Kind.FILE, 1, age?.let { now - it }, null)
        val entries = listOf(
            file("new", 60), file("old", PasteTarget.KEEP_SECONDS + 1), file("unknown", null),
            SftpEntry("dir", "/p/dir", SftpEntry.Kind.DIRECTORY, null, 0, null),
        )
        assertEquals(listOf("old"), PasteTarget.stale(entries, now).map { it.name })
    }

    @Test
    fun an_image_is_pasted_when_there_is_no_text_or_the_text_names_the_image_file() {
        val image = AppsCodec.CLIP_IMAGE
        val both = AppsCodec.CLIP_IMAGE or AppsCodec.CLIP_TEXT
        assertTrue(pastesImage(image, null))
        assertTrue(pastesImage(both, "file:///home/u/Imágenes/captura.png"))
        assertTrue(pastesImage(both, "/home/u/foto.JPG"))
        assertTrue(pastesImage(both, "C:\\Users\\u\\shot.png"))
        assertFalse(pastesImage(both, "Nombre\tTotal\nAna\t3"))
        assertFalse(pastesImage(both, "hola"))
        assertFalse(pastesImage(AppsCodec.CLIP_TEXT, "hola"))
    }

    @Test
    fun an_image_goes_to_the_private_folder_and_its_path_is_pasted_without_enter() = runBlocking {
        val sftp = MemorySftp("/home/demo")
        val written = ByteArrayOutputStream()
        val old = "/home/demo/.cache/titan-ssh/paste/old.png"
        val paste = TerminalPaste(MutableStateFlow(FakeSession(sftp)), { written.write(it) }, { true }, FixedClock)
        sftp.mkdirs("/home/demo/.cache/titan-ssh/paste")
        sftp.files[old] = byteArrayOf(1)
        sftp.times[old] = NOW - PasteTarget.KEEP_SECONDS - 10

        val png = Random.nextBytes(200_000)
        val path = assertNotNull(paste.image(png))

        assertTrue(Regex("^/home/demo/\\.cache/titan-ssh/paste/\\d{8}-\\d{6}-[a-z0-9]{4}-image\\.png$").matches(path), path)
        assertContentEquals(png, sftp.files[path])
        assertEquals("\u001B[200~$path\u001B[201~", written.toString())
        assertEquals(0x1C0, sftp.modes["/home/demo/.cache/titan-ssh/paste"])
        assertEquals(0x180, sftp.modes[path])
        assertFalse(old in sftp.files, "the old paste goes")
        assertNull(paste.notice.value)
        assertTrue(sftp.closed)
    }

    @Test
    fun several_files_are_pasted_one_after_another_and_windows_paths_are_native() = runBlocking {
        val sftp = MemorySftp("/C:/Users/demo")
        val written = ByteArrayOutputStream()
        val paste = TerminalPaste(MutableStateFlow(FakeSession(sftp)), { written.write(it) }, { false }, FixedClock)
        val paths = assertNotNull(paste.files(listOf(BytesUploadSource("a.txt", byteArrayOf(1)), BytesUploadSource("b c.txt", byteArrayOf(2)))))
        assertEquals(2, paths.size)
        assertTrue(paths.all { it.startsWith("C:\\Users\\demo\\AppData\\Local\\titan-ssh\\paste\\") }, paths.toString())
        assertEquals(paths.joinToString(" "), written.toString())
        assertTrue(sftp.modes.isEmpty(), "no chmod on Windows")
    }

    @Test
    fun without_sftp_nothing_is_written_and_the_user_is_told() = runBlocking {
        val written = ByteArrayOutputStream()
        val paste = TerminalPaste(MutableStateFlow(FakeSession(null)), { written.write(it) }, { true }, FixedClock)
        assertNull(paste.image(byteArrayOf(1, 2, 3)))
        assertEquals(0, written.size())
        val notice = assertNotNull(paste.notice.value)
        assertTrue(notice.error && "SFTP" in notice.text, notice.text)

        val offline = TerminalPaste(MutableStateFlow(null), { written.write(it) }, { true }, FixedClock)
        assertNull(offline.image(byteArrayOf(1)))
        assertEquals(0, written.size())
        assertTrue(assertNotNull(offline.notice.value).error)
    }

    @Test
    fun the_clipboard_gives_its_image_or_its_text() = runBlocking {
        val png = byteArrayOf(9, 9)
        assertTrue(readClipboardPaste { FakeClipboard(AppsCodec.CLIP_IMAGE, null, ClipImage.Png(png)) } is ClipboardPaste.Image)
        val text = readClipboardPaste { FakeClipboard(AppsCodec.CLIP_TEXT or AppsCodec.CLIP_IMAGE, "tabla", ClipImage.Png(png)) }
        assertEquals("tabla", (text as ClipboardPaste.Text).text)
        assertEquals(ClipboardPaste.TooBig, readClipboardPaste { FakeClipboard(AppsCodec.CLIP_IMAGE, null, ClipImage.TooBig) })
        assertEquals(ClipboardPaste.Nothing, readClipboardPaste { FakeClipboard(AppsCodec.CLIP_IMAGE, null, ClipImage.None) })
    }

    private class FakeClipboard(val kinds: Int, val text: String?, val image: ClipImage) : LocalClipboard {
        override fun state() = ClipState("1", null, kinds)
        override fun read() = text
        override fun readImage() = image
        override fun write(text: String, origin: String) = Unit
        override fun writeImage(png: ByteArray, origin: String) = true
    }

    private object FixedClock : Clock {
        override fun now(): Instant = Instant.fromEpochSeconds(NOW)
    }

    private class FakeSession(private val sftp: SshSftp?) : SshSession {
        override val state: StateFlow<SshConnectionState> = MutableStateFlow(SshConnectionState.CONNECTED)
        override suspend fun openShell(columns: Int, rows: Int): SshShell = error("no shell")
        override suspend fun openSftp(): SshSftp? = sftp
        override suspend fun close() = Unit
    }

    /** Files and folders in memory; every file written now is [NOW] old. */
    private class MemorySftp(val home: String) : SshSftp {
        val files = mutableMapOf<String, ByteArray>()
        val times = mutableMapOf<String, Long>()
        val dirs = mutableSetOf<String>()
        val modes = mutableMapOf<String, Int>()
        var closed = false

        override suspend fun canonicalize(path: String) = if (path == ".") home else path
        override suspend fun size(path: String) = files[path]?.size?.toLong()
        override suspend fun list(directory: String) = listEntries(directory).map { it.name }
        override suspend fun listEntries(directory: String) = files.keys.filter { it.substringBeforeLast('/') == directory }
            .map { SftpEntry(it.substringAfterLast('/'), it, SftpEntry.Kind.FILE, files.getValue(it).size.toLong(), times[it], null) }
        override suspend fun stat(path: String) = files[path]?.let { SftpEntry(path.substringAfterLast('/'), path, SftpEntry.Kind.FILE, it.size.toLong(), times[path], null) }
        override suspend fun writeFrom(path: String, offset: Long, nextBlock: suspend (ByteArray) -> Int) {
            check(path.substringBeforeLast('/') in dirs) { "no folder for $path" }
            val out = ByteArrayOutputStream()
            val buffer = ByteArray(8192)
            while (true) {
                val n = nextBlock(buffer)
                if (n < 0) break
                out.write(buffer, 0, n)
            }
            files[path] = out.toByteArray()
            times[path] = NOW
        }
        override suspend fun mkdirs(directory: String) {
            var d = directory
            while (d.length > 1) {
                dirs += d
                d = d.substringBeforeLast('/')
            }
        }
        override suspend fun write(path: String, bytes: ByteArray) = error("not used")
        override suspend fun read(path: String) = files.getValue(path)
        override suspend fun chmod(path: String, mode: Int) {
            modes[path] = mode
        }
        override suspend fun rename(from: String, to: String) = error("not used")
        override suspend fun remove(path: String) {
            files.remove(path)
        }
        override suspend fun close() {
            closed = true
        }
    }

    private companion object {
        const val NOW = 1_797_589_815L
    }
}
