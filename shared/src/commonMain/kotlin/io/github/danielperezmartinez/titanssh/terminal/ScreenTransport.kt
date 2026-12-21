package io.github.danielperezmartinez.titanssh.terminal

import io.github.danielperezmartinez.titanssh.config.ClipboardMode
import io.github.danielperezmartinez.titanssh.ssh.SshExecChannel
import io.github.danielperezmartinez.titanssh.ssh.SshSession
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeoutOrNull

/**
 * Client end of a remote desktop session (ADR-0029): `exec`s `titan-agent
 * --screen` over [session], asks for [quality] with `SCREEN_HELLO`, feeds the
 * screen frames into [screen] and acknowledges each frame once applied, which
 * is what lets the agent send the next ones. Input frames go the other way on
 * the same channel ([send]). While the destination's screen is out of reach
 * (Windows locked, UAC), the agent says so with `INPUT_READY` ([onBlocked]).
 *
 * There is no replay: a new connection starts with the screen's size and a
 * whole frame, and [screen] keeps showing the last image meanwhile.
 *
 * With a [clipboard], the clipboard is shared too (ADR-0038): the agent
 * answers `SCREEN_HELLO` with `APPS_READY`, and the `APPS_CLIP_*` frames go
 * between it and [clipboard] on this channel, as on a remote apps one.
 */
class ScreenTransport(
    private val session: SshSession,
    private val agent: AgentLaunch,
    private val screen: RemoteScreen,
    private val quality: Int,
    /** Asks the agent to pre-authorize itself first, where the desktop allows it (ADR-0031 §3). */
    private val unattended: Boolean = false,
    /** Called when the screen goes out of reach and comes back, on the reader: it must not block. */
    private val onBlocked: (blocked: Boolean) -> Unit = {},
    /**
     * Called on the first frame of this connection, or on the first blocked
     * state if the screen is out of reach from the start, on the reader: it
     * must not block.
     */
    private val onReady: () -> Unit,
) {
    /** The clipboard shared with the desktop; null when the session does not share it. */
    var clipboard: RemoteClipboard? = null

    /** What the user drops on the desktop (ADR-0039); null when the session takes no drops. */
    var drop: RemoteDrop? = null

    /** Gets what the user should know about the clipboard, on the reader: it must not block. */
    var onNotice: (String) -> Unit = {}

    private val stateMutex = Mutex()
    private val sendMutex = Mutex()
    private var channel: SshExecChannel? = null

    /** Whether this run got its first frame. */
    var ready: Boolean = false
        private set

    /** Why [run] ended without the agent ever sending the screen; null otherwise. */
    var unavailable: AgentIssue? = null
        private set

    private var refusal: String? = null

    /** Opens the `--screen` channel and reads the agent's frames until it closes. */
    suspend fun run() = coroutineScope {
        val args = if (unattended) arrayOf("--screen", "--unattended") else arrayOf("--screen")
        val ch = session.exec(agent.command(*args))
        stateMutex.withLock { channel = ch }
        val stderr = StringBuilder()
        val stderrJob = launch {
            ch.errors.collect { if (stderr.length < MAX_STDERR) stderr.append(it.decodeToString()) }
        }
        val decoder = AgentProtocol.FrameDecoder()
        try {
            val clip = clipboard
            clip?.connecting()
            val flags = when (clip?.mode) {
                null, ClipboardMode.OFF -> 0
                ClipboardMode.AUTO -> ScreenCodec.HELLO_CLIPBOARD
                ClipboardMode.MANUAL -> ScreenCodec.HELLO_CLIPBOARD or ScreenCodec.HELLO_CLIP_MANUAL
            } or (if (drop != null) ScreenCodec.HELLO_DROP else 0)
            drop?.connecting()
            send(AgentFrame.ScreenHello(ScreenCodec.VERSION, quality, flags))
            ch.output.collect { chunk ->
                for (frame in decoder.feed(chunk)) {
                    if (frame is AgentFrame.Bye) {
                        if (!ready) refusal = frame.reason.orEmpty()
                        continue
                    }
                    if (frame is AppsFrame.Notice) {
                        if (frame.text.startsWith(CLIP_TOO_BIG)) onNotice(CLIP_TOO_BIG_TEXT)
                        continue
                    }
                    if (frame is AppsFrame.Ready) drop?.ready(frame.flags)
                    if (frame is DropFrame) {
                        drop?.receive(frame)
                        continue
                    }
                    if (frame is AppsFrame.Ready || frame is AppsFrame.ClipOffer || frame is AppsFrame.ClipGet ||
                        frame is AppsFrame.ClipText || frame is AppsFrame.ClipData
                    ) {
                        clipboard?.receive(frame as AppsFrame)
                        continue
                    }
                    if (frame is AgentFrame.InputReady) {
                        markReady()
                        onBlocked(frame.blocked)
                        continue
                    }
                    val ack = screen.apply(frame)
                    if (ack != null) {
                        markReady()
                        send(AgentFrame.ScreenAck(ack))
                    }
                }
            }
        } catch (e: AgentProtocolException) {
            // A frame this client cannot use: the connection is no good.
            if (!ready) unavailable = AgentIssue(AgentDiagnostics.E_PROTOCOL, e.message ?: "bad screen frame")
            runCatching { ch.close() }
        } finally {
            stateMutex.withLock { channel = null }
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
        val ch = stateMutex.withLock { channel } ?: return
        runCatching { ch.close() }
    }

    private companion object {
        const val MAX_STDERR = 4096

        /** The agent's notice that what was copied on the destination is too big to share. */
        const val CLIP_TOO_BIG = "E_APP_CLIP_SIZE"
        const val CLIP_TOO_BIG_TEXT =
            "Lo copiado en el destino es demasiado grande para traerlo (máximo 1 MB de texto o 32 MB de imagen)."
        const val STDERR_GRACE_MILLIS = 1_000L
    }
}
