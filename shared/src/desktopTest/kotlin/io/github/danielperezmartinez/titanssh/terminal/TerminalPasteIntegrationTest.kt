package io.github.danielperezmartinez.titanssh.terminal

import io.github.danielperezmartinez.titanssh.ssh.SshCredentials
import io.github.danielperezmartinez.titanssh.ssh.SshEndpoint
import io.github.danielperezmartinez.titanssh.ssh.SshSession
import io.github.danielperezmartinez.titanssh.ssh.createSshConnector
import java.io.ByteArrayOutputStream
import java.io.File
import kotlin.random.Random
import kotlin.test.Test
import kotlin.test.assertContentEquals
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking

/**
 * Pasting an image on a terminal's line against a real server, Linux or
 * Windows: it lands in the paste folder, private on Unix, and its native path
 * is what gets written. Opt-in, like SshjSftpIntegrationTest: set
 * TITAN_SSH_TEST_HOST/USER (+ _PORT) and TITAN_SSH_TEST_KEY or
 * TITAN_SSH_TEST_PASSWORD. It removes the file it pastes.
 */
class TerminalPasteIntegrationTest {

    private fun connect(): SshSession? {
        val host = System.getenv("TITAN_SSH_TEST_HOST")
        val user = System.getenv("TITAN_SSH_TEST_USER")
        val key = System.getenv("TITAN_SSH_TEST_KEY")
        val password = System.getenv("TITAN_SSH_TEST_PASSWORD")
        if (host == null || user == null || (key == null && password == null)) {
            println("[integration] terminal paste skipped: set TITAN_SSH_TEST_HOST/USER and _KEY or _PASSWORD")
            return null
        }
        val port = System.getenv("TITAN_SSH_TEST_PORT")?.toIntOrNull() ?: 22
        val creds = if (key != null) {
            SshCredentials.PrivateKey(File(key).readText().toCharArray(), System.getenv("TITAN_SSH_TEST_PASSPHRASE")?.toCharArray())
        } else {
            SshCredentials.Password(password!!.toCharArray())
        }
        return runBlocking { createSshConnector().connect(SshEndpoint(host, port, user), creds, { true }, keepAliveSeconds = 0) }
    }

    @Test
    fun an_image_lands_in_the_paste_folder_and_its_native_path_is_written() {
        val session = connect() ?: return
        runBlocking {
            val written = ByteArrayOutputStream()
            val paste = TerminalPaste(MutableStateFlow(session), { written.write(it) }, { true })
            val png = Random.nextBytes(3_000_000)
            val path = assertNotNull(paste.image(png), paste.notice.value?.text)
            val sftp = assertNotNull(session.openSftp())
            try {
                val home = sftp.canonicalize(".")
                val windows = PasteTarget.isWindows(home)
                val folder = PasteTarget.folder(home)
                assertEquals(PasteTarget.nativePath(folder), path.substringBeforeLast(if (windows) '\\' else '/'))
                val remote = if (windows) "/" + path.replace('\\', '/') else path
                assertContentEquals(png, sftp.read(remote))
                assertEquals("\u001B[200~${PasteTarget.quoted(path, windows)}\u001B[201~", written.toString())
                if (!windows) {
                    assertEquals(0x1C0, assertNotNull(sftp.stat(folder)?.permissions) and 0x1FF)
                    assertEquals(0x180, assertNotNull(sftp.stat(remote)?.permissions) and 0x1FF)
                }
                println("[integration] pasted to $path")
                sftp.remove(remote)
                assertTrue(paste.notice.value == null)
            } finally {
                sftp.close()
                session.close()
            }
        }
    }
}
