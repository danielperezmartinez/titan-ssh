package io.github.danielperezmartinez.titanssh.terminal

import io.github.danielperezmartinez.titanssh.config.ClipboardMode
import io.github.danielperezmartinez.titanssh.ssh.SshExecChannel
import io.github.danielperezmartinez.titanssh.ssh.SshSession
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeoutOrNull

/**
 * Client end of a remote apps session (ADR-0034): `exec`s `titan-agent
 * --apps` over [session], publishes [apps] with `APPS_HELLO`, asks for the
 * catalog, feeds the windows' frames into [remote] and acknowledges each
 * window's frame once applied. Input and window commands go the other way on
 * the same channel ([send]).
 *
 * There is no replay: a new connection announces every window again, and
 * [remote] keeps the windows of the last one, with their last image, until
 * then ([RemoteApps.connectionStarted]); those it does not announce within
 * [STALE_GRACE_MILLIS] close.
 */
class AppsTransport(
    private val session: SshSession,
    private val agent: AgentLaunch,
    private val remote: RemoteApps,
    private val quality: Int,
    private val apps: List<String>,
    /** Whether the host's pointer follows a plain hover over the focused window. */
    private val hover: Boolean,
    /** How text and images go between the two clipboards (ADR-0038). */
    private val clipboard: ClipboardMode,
    /** Whether the user can drop on the windows (ADR-0039). */
    private val drop: Boolean = false,
    /** Called once the agent answers, on the reader: it must not block. */
    private val onReady: () -> Unit,
) {
    private val stateMutex = Mutex()
    private val sendMutex = Mutex()
    private var channel: SshExecChannel? = null

    // Closed before or while [run] opened the channel: it closes it at once.
    private var closed = false

    /** Whether this run heard from the agent. */
    var ready: Boolean = false
        private set

    /** Why [run] ended without the agent ever answering; null otherwise. */
    var unavailable: AgentIssue? = null
        private set

    /** Opens the `--apps` channel and reads the agent's frames until it closes. */
    suspend fun run() = coroutineScope {
        if (stateMutex.withLock { closed }) return@coroutineScope
        val ch = session.exec(agent.command("--apps"))
        if (stateMutex.withLock { if (!closed) channel = ch; closed }) {
            runCatching { ch.close() }
            return@coroutineScope
        }
        val stderr = StringBuilder()
        val stderrJob = launch {
            ch.errors.collect { if (stderr.length < MAX_STDERR) stderr.append(it.decodeToString()) }
        }
        remote.connectionStarted()
        val staleJob = launch {
            delay(STALE_GRACE_MILLIS)
            remote.dropStale()
        }
        val decoder = AgentProtocol.FrameDecoder()
        var refusal: String? = null
        try {
            send(AppsFrame.Hello(AppsCodec.VERSION, quality, apps, hover, clipboard != ClipboardMode.OFF, clipboard == ClipboardMode.MANUAL, drop))
            send(AppsFrame.Catalog())
            ch.output.collect { chunk ->
                for (frame in decoder.feed(chunk)) {
                    if (frame is AgentFrame.Bye) {
                        if (!ready) refusal = frame.reason.orEmpty()
                        continue
                    }
                    markReady()
                    remote.apply(frame)?.let { send(it) }
                }
            }
        } catch (e: AgentProtocolException) {
            if (!ready) unavailable = AgentIssue(AgentDiagnostics.E_PROTOCOL, e.message ?: "bad apps frame")
            runCatching { ch.close() }
        } finally {
            stateMutex.withLock { channel = null }
            staleJob.cancel()
        }
        if (!ready && unavailable == null) {
            withTimeoutOrNull(STDERR_GRACE_MILLIS) { stderrJob.join() }
            val status = runCatching { ch.close() }.getOrNull()
            unavailable = refusal?.takeIf { it.isNotEmpty() }?.let(AgentDiagnostics::parseReason)
                ?: AgentDiagnostics.classifyFrontExit(stderr.toString(), status)
        }
        stderrJob.cancel()
    }

    private fun markReady() {
        if (!ready) {
            ready = true
            onReady()
        }
    }

    /** Sends [frame] if the channel is open; drops it otherwise. */
    suspend fun send(frame: AgentFrame) {
        val ch = stateMutex.withLock { channel } ?: return
        runCatching { sendMutex.withLock { ch.send(AgentProtocol.encode(frame)) } }
    }

    /** Closes the channel; the agent releases what was left pressed. */
    suspend fun close() {
        val ch = stateMutex.withLock {
            closed = true
            channel
        } ?: return
        runCatching { ch.close() }
    }

    companion object {
        /** How long the windows of the last connection wait to be announced again. */
        const val STALE_GRACE_MILLIS = 4_000L
        private const val MAX_STDERR = 4096
        private const val STDERR_GRACE_MILLIS = 1_000L
    }
}
