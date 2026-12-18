package io.github.danielperezmartinez.titanssh.terminal

import io.github.danielperezmartinez.titanssh.ssh.SshConnectionState
import io.github.danielperezmartinez.titanssh.ssh.SshExecChannel
import io.github.danielperezmartinez.titanssh.ssh.SshSession
import io.github.danielperezmartinez.titanssh.ssh.SshShell
import java.io.File
import java.nio.file.Files
import java.nio.file.attribute.PosixFilePermissions
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeout

/**
 * A remote apps session (ADR-0034) against a real `titan-agent --apps`
 * running on this machine, without SSH: the client's transport and window
 * state against the agent's frames. It publishes Konsole, sees its windows
 * (only looking at them), opens a new one, closes it from the client and
 * checks that a new connection keeps the same windows. Opt-in, on a KDE
 * Plasma Wayland desktop: TITAN_APPS_AGENT_BIN (a canary agent) and
 * TITAN_APPS_TEST=1.
 */
class AppsTransportLocalTest {

    private class Surface(override val width: Int, override val height: Int) : ScreenSurface {
        override fun write(pixels: IntArray, x: Int, y: Int, w: Int, h: Int) {}
    }

    /** Each exec runs the agent locally with `--apps`, whatever the command says. */
    private class LocalSession(private val bin: File, private val stateDir: File) : SshSession {
        val processes = mutableListOf<Process>()
        override val state = MutableStateFlow(SshConnectionState.CONNECTED)
        override suspend fun openShell(columns: Int, rows: Int): SshShell = error("not used")
        override suspend fun close() {}

        override suspend fun exec(command: String): SshExecChannel {
            val log = File(stateDir, "agent-${processes.size}.log")
            val p = ProcessBuilder(bin.path, "--apps", "--state-dir", stateDir.path).redirectError(log).start()
            processes += p
            println("[integration] agent pid ${p.pid()} log $log")
            return object : SshExecChannel {
                override val output: Flow<ByteArray> = read(p.inputStream)
                override val errors: Flow<ByteArray> = kotlinx.coroutines.flow.emptyFlow()
                override suspend fun send(data: ByteArray) = withContext(Dispatchers.IO) {
                    p.outputStream.write(data)
                    p.outputStream.flush()
                }
                override suspend fun close(): Int? = withContext(Dispatchers.IO) {
                    runCatching { p.outputStream.close() }
                    if (!p.waitFor(3, java.util.concurrent.TimeUnit.SECONDS)) p.destroy()
                    p.waitFor()
                }
            }
        }

        private fun read(input: java.io.InputStream): Flow<ByteArray> = flow {
            val buf = ByteArray(64 * 1024)
            while (true) {
                val n = input.read(buf)
                if (n < 0) break
                emit(buf.copyOf(n))
            }
        }.flowOn(Dispatchers.IO)
    }

    @Test
    fun shows_launches_and_closes_konsole_windows() {
        val bin = System.getenv("TITAN_APPS_AGENT_BIN")?.let(::File)
        if (bin == null || System.getenv("TITAN_APPS_TEST") != "1") {
            println("[integration] remote apps skipped: set TITAN_APPS_AGENT_BIN and TITAN_APPS_TEST=1")
            return
        }
        val stateDir = Files.createTempDirectory("titan-apps-", PosixFilePermissions.asFileAttribute(PosixFilePermissions.fromString("rwx------"))).toFile()
        val session = LocalSession(bin, stateDir)
        val launch = AgentLaunch(bin.path, RemoteShell.POSIX)
        val apps = RemoteApps(newSurface = ::Surface)
        fun konsoles() = apps.windows.value.filter { it.appId == "org.kde.konsole" }

        var stuck = false
        val watchdog = Thread {
            runCatching { Thread.sleep(90_000) }.onSuccess {
                stuck = true
                println("[integration] stuck: SIGQUIT to the agents, their logs stay in $stateDir")
                session.processes.filter { it.isAlive }.forEach { ProcessBuilder("kill", "-QUIT", it.pid().toString()).start().waitFor() }
            }
        }.apply { isDaemon = true; start() }
        try {
        runBlocking {
            val t1 = AppsTransport(session, launch, apps, ScreenCodec.QUALITY_AUTO, listOf("org.kde.konsole"), hover = false, clipboard = io.github.danielperezmartinez.titanssh.config.ClipboardMode.OFF) {}
            val j1 = launch { t1.run() }
            withTimeout(15_000) { while (apps.catalog.value == null) delay(20) }
            val catalog = apps.catalog.value!!
            assertTrue(catalog.any { it.id == "org.kde.konsole" && it.icon != null }, "Konsole in the catalog with its icon")
            println("[integration] catalog: ${catalog.size} apps")
            withTimeout(15_000) { while (konsoles().none { it.frame > 0 }) delay(20) }
            val before = konsoles().map { it.key }.toSet()
            konsoles().forEach { println("[integration] window ${it.key} '${it.title}' ${it.frameWidth}x${it.frameHeight} content=${it.content}") }

            t1.send(AppsFrame.Launch("org.kde.konsole"))
            val opened = withTimeout(20_000) {
                var w: RemoteAppWindow? = null
                while (w == null) {
                    w = konsoles().firstOrNull { it.key !in before && it.frame > 0 }
                    delay(20)
                }
                w
            }
            println("[integration] opened '${opened.title}' content=${opened.content}")
            assertTrue(opened.content.width > 0 && opened.content.height > 0)

            t1.send(AppsFrame.Close(assertNotNull(apps.numberOf(opened.key))))
            withTimeout(10_000) { while (konsoles().any { it.key == opened.key }) delay(20) }

            // A new connection: the same windows, with the same keys.
            t1.close()
            j1.join()
            var ready = false
            val t2 = AppsTransport(session, launch, apps, ScreenCodec.QUALITY_AUTO, listOf("org.kde.konsole"), hover = false, clipboard = io.github.danielperezmartinez.titanssh.config.ClipboardMode.OFF) { ready = true }
            val j2 = launch { t2.run() }
            withTimeout(15_000) { while (!ready) delay(20) }
            println("[integration] second connection")
            withTimeout(15_000) { while (konsoles().any { it.stale } || konsoles().none { it.frame > 0 }) delay(20) }
            assertEquals(before, konsoles().map { it.key }.toSet())
            println("[integration] same windows; closing")
            t2.close()
            println("[integration] closed")
            j2.join()
            println("[integration] done")
        }
        } finally {
            watchdog.interrupt()
            session.processes.forEach { it.destroyForcibly() }
        }
        if (!stuck) stateDir.deleteRecursively()
    }
}
