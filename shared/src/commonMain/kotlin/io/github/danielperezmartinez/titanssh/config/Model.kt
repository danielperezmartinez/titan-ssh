package io.github.danielperezmartinez.titanssh.config

import io.github.danielperezmartinez.titanssh.AppChannel
import io.github.danielperezmartinez.titanssh.secret.SshKeyType
import kotlinx.serialization.Serializable

/**
 * Configuration domain model for the "Configuración" area (see the visual
 * decision [[Arquitectura de dos áreas Configuración y Sesiones]]).
 *
 * A [Host] describes *where and how to connect* and is reusable; a [Session]
 * describes *what to do on connect* and references a host, optionally overriding
 * some of its defaults. Start scripts implement the automation task
 * ([[Scripts de inicio por sesión]]); the global [LibraryScript] library lets a
 * session reuse a script by reference (ADR-0013).
 *
 * These types are serialized to JSON on an app-private file by the config store.
 * They never hold secret material: passwords, passphrases and software keys are
 * referenced by a [SecretStore][io.github.danielperezmartinez.titanssh.secret.SecretStore] ref, and a
 * hardware-backed key by its OS-key-store alias (ADR-0001 / ADR-0005). Only the
 * *reference*, never the value, lives here.
 */

/** Host-key trust policy for a host (maps to the known_hosts verifier, ADR-0005). */
enum class HostKeyPolicy {
    /** Trust on first use: accept a new key after confirmation, then pin it. */
    TOFU,

    /** Only connect if the host key is already known; never accept a new one. */
    STRICT,
}

/**
 * Session resilience level against network micro-cuts (ADR-0003). Only the level
 * is configured here; the reconnection engine is built in
 * [[Resiliencia de sesión ante microcortes de red]].
 */
enum class ResilienceLevel {
    /** Client-side reconnect and scrollback restore. The guaranteed minimum. */
    BASE,

    /** Wrap the session in a remote multiplexer (tmux/screen) when available. */
    AUTO_MULTIPLEXER,

    /** titan-ssh's own persistent agent on the destination (full persistence). */
    AGENT,
}

/**
 * How a host authenticates. Config-level counterpart of the runtime
 * [AuthMethod][io.github.danielperezmartinez.titanssh.secret.AuthMethod]: it carries only references,
 * resolved to live credentials at connect time via the SecretStore.
 */
@Serializable
sealed interface HostAuth {

    /** Password authentication (fallback, ADR-0005). Password held by ref. */
    @Serializable
    data class Password(val secretRef: String) : HostAuth

    /**
     * Software-held private key (fallback): key bytes custodied by the
     * SecretStore under [secretRef], optional passphrase under [passphraseRef].
     */
    @Serializable
    data class SoftwareKey(
        val keyType: SshKeyType = SshKeyType.ED25519,
        val secretRef: String,
        val passphraseRef: String? = null,
    ) : HostAuth

    /**
     * Hardware-backed, non-exportable key (the v1 goal). The private key never
     * leaves the OS key store; only its [alias] is referenced.
     */
    @Serializable
    data class HardwareKey(
        val keyType: SshKeyType = SshKeyType.ECDSA_P256,
        val alias: String,
    ) : HostAuth
}

/**
 * Terminal appearance override. `null` fields inherit from the level below
 * (session → host → global default), so a session need only set what it changes.
 */
@Serializable
data class TerminalAppearance(
    val fontFamily: String? = null,
    val fontSize: Int? = null,
    /** Id of a color theme; `null` uses the default ANSI palette. */
    val colorTheme: String? = null,
)

/** Kind of port forwarding for a [Tunnel]. */
enum class TunnelType {
    /** Local forward: listen locally, forward to a destination via the server. */
    LOCAL,

    /** Remote forward: the server listens and forwards back to us. */
    REMOTE,

    /** Dynamic SOCKS proxy on a local port. */
    DYNAMIC_SOCKS,
}

/** A port-forwarding tunnel attached to a session. */
@Serializable
data class Tunnel(
    val id: String,
    val type: TunnelType,
    val label: String = "",
    val enabled: Boolean = true,
    val listenHost: String = "127.0.0.1",
    val listenPort: Int,
    /** Destination host/port for LOCAL/REMOTE; ignored for DYNAMIC_SOCKS. */
    val destinationHost: String? = null,
    val destinationPort: Int? = null,
    /**
     * The user confirmed that this tunnel [listensOnNetwork]. Without it such a
     * tunnel is not opened.
     */
    val allowFromNetwork: Boolean = false,
)

/**
 * Whether other devices can reach this tunnel: a local or SOCKS tunnel whose
 * listen address is not loopback. A remote forward listens on the server,
 * where its `GatewayPorts` decides.
 */
val Tunnel.listensOnNetwork: Boolean
    get() = type != TunnelType.REMOTE && !isLoopbackAddress(listenHost)

/** Whether [host] is a loopback address; blank counts, as tunnels then listen on `127.0.0.1`. */
internal fun isLoopbackAddress(host: String): Boolean {
    val h = host.trim().removePrefix("[").removeSuffix("]").lowercase()
    if (h.isEmpty() || h == "localhost" || h == "::1" || h == "0:0:0:0:0:0:0:1") return true
    val octets = h.split('.').map { it.toIntOrNull() }
    return octets.size == 4 && octets.all { it != null && it in 0..255 } && octets[0] == 127
}

/** Phase in which a [SessionScript] runs. */
enum class ScriptPhase {
    /** Runs locally before the connection is opened. */
    PRE_CONNECT_LOCAL,

    /** Runs as soon as the remote shell opens. */
    ON_SHELL_START,

    /** Runs once the prompt is ready. */
    POST_INIT,

    /** Runs when the session reconnects after a micro-cut. */
    ON_RECONNECT,

    /** Not run automatically; launched by hand from the session's scripts menu. */
    ON_DEMAND,
}

/** What to do with the script chain when one script fails. */
enum class ScriptFailurePolicy { CONTINUE, ABORT }

/**
 * How the ON_RECONNECT phase behaves, coherent with the resilience model
 * (ADR-0003 / [[Resiliencia de sesión ante microcortes de red]]).
 */
enum class ReconnectBehavior {
    /** Re-run the whole start chain. */
    RERUN_ALL,

    /** Only restore the working directory (`cd`). */
    RESTORE_CD_ONLY,

    /** Do nothing on reconnect. */
    NONE,
}

/** Fine-grained behavior of a single [SessionScript]. */
@Serializable
data class ScriptBehavior(
    /** Silent (not echoed to the terminal) vs visible. */
    val silent: Boolean = false,
    /** Wait for it to finish (sequential, with [timeoutSeconds]) vs fire-and-forget. */
    val waitForCompletion: Boolean = true,
    val timeoutSeconds: Int? = null,
    val onFailure: ScriptFailurePolicy = ScriptFailurePolicy.CONTINUE,
    /** Optional delay before running. */
    val delaySeconds: Int? = null,
    /** Wait for this pattern before sending (expect "password:"). */
    val expectPattern: String? = null,
)

/**
 * One start script of a session ([[Scripts de inicio por sesión]]). Order is the
 * index within [Session.scripts]; scripts are reordered by moving list items.
 *
 * It is either the session's own script or, when [libraryScriptId] is set, a
 * reference to a [LibraryScript] (ADR-0013). A reference only owns how the
 * session uses the script: [id], [enabled], [phase] and [reconnectBehavior].
 * Its [label], [body], [behavior], [envVars] and [secretRefs] are ignored and
 * taken from the library when the session is resolved
 * ([TitanConfig.effectiveScripts]).
 */
@Serializable
data class SessionScript(
    val id: String,
    val label: String,
    val enabled: Boolean = true,
    val phase: ScriptPhase = ScriptPhase.ON_SHELL_START,
    /** The command(s) to run; may contain `${'$'}{VAR}` placeholders. */
    val body: String = "",
    /** If set, this is a reference to the [LibraryScript] with this id. */
    val libraryScriptId: String? = null,
    val behavior: ScriptBehavior = ScriptBehavior(),
    /** Only meaningful when [phase] is [ScriptPhase.ON_RECONNECT]. */
    val reconnectBehavior: ReconnectBehavior = ReconnectBehavior.RERUN_ALL,
    /** Environment variables to export before running. */
    val envVars: Map<String, String> = emptyMap(),
    /** Secrets injected from the SecretStore (never inlined as plaintext). */
    val secretRefs: List<String> = emptyList(),
)

/**
 * A reusable script in the global library (the "Scripts" tab), which replaced
 * the former snippets (ADR-0013). It holds what is reused: the command and how
 * it runs. A session uses it through a [SessionScript] reference, which adds the
 * phase, position, enabled flag and reconnect behavior; any library script can
 * also be run on demand from an open session.
 */
@Serializable
data class LibraryScript(
    val id: String,
    val name: String,
    /** The command(s) to run; may contain `${'$'}{VAR}` placeholders. */
    val body: String = "",
    val tags: List<String> = emptyList(),
    val behavior: ScriptBehavior = ScriptBehavior(),
    /** Environment variables to export before running. */
    val envVars: Map<String, String> = emptyMap(),
    /** Secrets injected from the SecretStore (never inlined as plaintext). */
    val secretRefs: List<String> = emptyList(),
)

/**
 * Which list a [Group] organizes. Hosts and sessions have independent groups:
 * a host only goes in a hosts group and a session in a sessions group.
 */
enum class GroupScope { HOSTS, SESSIONS }

/**
 * A folder of the hosts list or of the sessions list (see [GroupScope]).
 * [parentId] nests it inside another group of the same list; `null` puts it at
 * the top. [collapsed] remembers whether its folder was left folded. Ids are
 * unique within one list.
 */
@Serializable
data class Group(
    val id: String,
    val name: String,
    val parentId: String? = null,
    val collapsed: Boolean = false,
)

/**
 * A reusable host: where and how to connect. Referenced by [Session]s, which may
 * override some fields.
 */
@Serializable
data class Host(
    val id: String,
    val alias: String,
    val hostname: String,
    val port: Int = 22,
    val username: String,
    val auth: HostAuth,
    val hostKeyPolicy: HostKeyPolicy = HostKeyPolicy.TOFU,
    val keepAliveSeconds: Int = 30,
    /** Another host used as a ProxyJump (bastion), by id; `null` if direct. */
    val proxyJumpHostId: String? = null,
    val appearance: TerminalAppearance? = null,
    val groupId: String? = null,
    val tags: List<String> = emptyList(),
    /** ASCII marker used as the row icon (visual language). */
    val marker: String = "[+]",
    val colorHex: String? = null,
)

/**
 * Whether this app offers the type: an [SessionType.experimental] one only in
 * the canary (ADR-0027). The stable app can still hold a session of such a type
 * (a configuration imported from the canary): it lists it, but does not open it.
 */
val SessionType.offered: Boolean get() = !experimental || AppChannel.isCanary

/**
 * What a session opens (ADR-0016). An [experimental] type is still being
 * compared on real devices: only the canary offers it ([offered]).
 */
@Serializable
enum class SessionType(val experimental: Boolean = false) {
    /** A terminal on the destination's shell. */
    TERMINAL,

    /**
     * The phone as the destination's touchpad and keyboard, through
     * `titan-agent --input`. The terminal fields (working directory, scripts,
     * tunnels, resilience level and appearance) do not apply; they are kept,
     * so switching the type back loses nothing.
     */
    MOUSEPAD,

    /**
     * A read-only file browser of the destination over SFTP, with downloads
     * (ADR-0021). Only the working directory applies, as the folder it opens
     * in; the other terminal fields are kept, as with [MOUSEPAD].
     */
    SFTP,

    /**
     * The destination's screen, seen and controlled through `titan-agent
     * --screen` (ADR-0029): the mouse pad's input plus the image. Only
     * [Session.desktop] and the mouse pad's pointer settings apply; the
     * terminal fields are kept, as with [MOUSEPAD].
     */
    DESKTOP,

    /**
     * Some apps of the destination as windows of this device, through
     * `titan-agent --apps` (ADR-0034): the same instance as on the
     * destination's desktop, usable from both at once. Only [Session.apps]
     * applies. Experimental.
     */
    APPS(experimental = true),
}

/** One app of the destination that a remote apps session shows (ADR-0034). */
@Serializable
data class PublishedApp(
    /** Its id on the destination: the `.desktop` file's name without the extension. */
    val id: String,
    /** The name the destination's catalog gave it, to show before connecting. */
    val name: String = id,
    /**
     * Whether its windows stay off the destination's monitors while the desktop
     * app uses them (ADR-0037). A phone always takes them to a screen of its own.
     */
    val hidden: Boolean = true,
)

/** A remote apps session's own settings (ADR-0034). */
@Serializable
data class AppsSettings(
    /** The apps whose windows the session shows; empty until the user picks some. */
    val apps: List<PublishedApp> = emptyList(),
    val quality: DesktopQuality = DesktopQuality.AUTO,
    /**
     * Whether the host's pointer follows the client's on a plain hover over the
     * window with the focus (ADR-0034): hover effects and the pointer's shape
     * then answer as it moves. Off, it moves only to press, drag and scroll.
     */
    val hover: Boolean = true,
    /**
     * How text and images go between this device's clipboard and the host's
     * (ADR-0036, ADR-0038). Automatic: what is copied in the session's windows
     * comes here, and what is copied here goes only when it is pasted in them.
     * Documents of before it had a `clipboard` flag instead ([ConfigMigration]).
     */
    val clipboardMode: ClipboardMode = ClipboardMode.AUTO,
)

/** How a session's clipboard is shared with the host's (ADR-0038). */
@Serializable
enum class ClipboardMode {
    /** Pasting in the session's windows takes this device's; what is copied in them comes here. */
    AUTO,

    /** Each keeps its own: only what the user picks in the clipboard panel crosses. */
    MANUAL,

    /** Nothing crosses. */
    OFF,
}

/** How sharp a remote desktop's image is against the bandwidth it takes (ADR-0029). */
enum class DesktopQuality {
    /** JPEG for photos and gradients, its quality following the link; text stays lossless. */
    AUTO,

    /** Everything lossless: exact, and more bandwidth on photos and video. */
    HIGH,

    /** JPEG at a low quality: for slow links. */
    LOW,
}

/** A remote desktop session's own settings (ADR-0029). */
@Serializable
data class DesktopSettings(
    val quality: DesktopQuality = DesktopQuality.AUTO,
    /**
     * Pre-authorize the agent on each connection where the destination's
     * desktop allows it, so its consent dialog never shows (ADR-0031 §3; KDE
     * and GNOME on Wayland). The agent panel shows it and takes it away.
     */
    val unattended: Boolean = false,
    /**
     * How the viewer shows the screen, as the user left it: fitted to the
     * view, or one screen pixel per view pixel ([[Controles del visor del
     * escritorio remoto con barra movible]]).
     */
    val actualSize: Boolean = false,
    /** The viewer's zoom over [actualSize]'s scale, 1 to [MAX_DESKTOP_ZOOM]. */
    val zoom: Float = 1f,
    /** Whether a cropped screen shows its minimap. */
    val minimap: Boolean = true,
    /**
     * Full screen's floating bar, folded: gone until a mouse reaches the
     * screen's edge (true), or kept small (false).
     */
    val barHides: Boolean = false,
    /** Where the user dragged the floating bar: 0..1 of the room left around it, across and down. */
    val barX: Float = 0.5f,
    val barY: Float = 0f,
    /** How the clipboard is shared with the host's: manual, as a computer apart (ADR-0038). */
    val clipboardMode: ClipboardMode = ClipboardMode.MANUAL,
)

/** The largest zoom of the remote desktop viewer. */
const val MAX_DESKTOP_ZOOM = 4f

/**
 * What launching a saved session does when it already has instances open in
 * tabs or alive on its destination (ADR-0020). Only levels 2 and 3 keep
 * anything on the destination to re-attach to.
 */
enum class ReopenMode {
    /** Offer to re-attach to each instance or to open a new parallel one. */
    ASK,

    /** Re-attach to the principal instance, as before ADR-0020. */
    ATTACH,

    /** Always open a new parallel instance. */
    PARALLEL,
}

/** How a mouse pad session moves the pointer and scrolls (ADR-0016 §1). */
@Serializable
data class MousepadSettings(
    /** Multiplies the pointer speed; 1 is the default. */
    val pointerSpeed: Float = 1f,
    /**
     * Content follows the fingers, as on the phone itself and on Windows'
     * touchpads; false scrolls like a mouse wheel.
     */
    val naturalScroll: Boolean = true,
)

/**
 * A session: what to do on connect. References a [Host] and adds its own
 * scripts, tunnels, working directory, resilience level and appearance, and may
 * override the host's username/port. Its [type] says what it opens: a terminal,
 * a mouse pad, a file browser or a remote desktop.
 */
@Serializable
data class Session(
    val id: String,
    val name: String,
    val hostId: String,
    val usernameOverride: String? = null,
    val portOverride: Int? = null,
    /** Working directory to `cd` into first; a first-class session field. */
    val initialDirectory: String? = null,
    val resilienceLevel: ResilienceLevel = ResilienceLevel.BASE,
    val scripts: List<SessionScript> = emptyList(),
    val tunnels: List<Tunnel> = emptyList(),
    val appearance: TerminalAppearance? = null,
    val groupId: String? = null,
    val tags: List<String> = emptyList(),
    val marker: String = "[+]",
    val colorHex: String? = null,
    /** A field with a default: documents written before it read as terminals. */
    val type: SessionType = SessionType.TERMINAL,
    val mousepad: MousepadSettings = MousepadSettings(),
    /** A field with a default, so the configuration version does not change (ADR-0029). */
    val desktop: DesktopSettings = DesktopSettings(),
    /** A field with a default, so the configuration version does not change (ADR-0034). */
    val apps: AppsSettings = AppsSettings(),
    /** What launching it again does while it has instances (ADR-0020). */
    val reopen: ReopenMode = ReopenMode.ASK,
)

/** App-wide options, not tied to a host or a session (Configuración → Ajustes). */
@Serializable
data class AppSettings(
    /**
     * Lets the system and other apps capture the app's screen: screenshots,
     * screen recordings and the recents thumbnail. Off by default. Only some
     * platforms can enforce it ([isScreenCaptureControlSupported]).
     */
    val allowScreenCapture: Boolean = false,
    /**
     * The keys of the bar above the keyboard, by `KeyBarKey.id`, in order; the
     * terminal and the mouse pad share it. Null until the user configures it,
     * so they get the default bar of their build.
     */
    val keyBar: List<String>? = null,
    /** What the app does with a downloaded update (ADR-0025). */
    val updates: UpdatePolicy = UpdatePolicy.AUTO,
    /**
     * Lets the phone keyboard offer suggestions in the terminal and the mouse
     * pad (Android). Off by default, like a terminal; it never learns what is
     * typed either way.
     */
    val keyboardSuggestions: Boolean = false,
    /** Shows `[abc]` on the key bar, to flip [keyboardSuggestions] on the spot. */
    val keyboardSuggestionsButton: Boolean = false,
)

/** When a verified update is installed (ADR-0025). */
@Serializable
enum class UpdatePolicy {
    /** On its own, without closing an open tab: at exit, or in the background on Android. */
    AUTO,

    /** Only when the user taps install. */
    ASK,
}

/**
 * Root of the persisted configuration. One JSON document holds the whole
 * "Configuración" area. [version] lets future migrations detect the shape.
 */
@Serializable
data class TitanConfig(
    val version: Int = CURRENT_VERSION,
    val hosts: List<Host> = emptyList(),
    val sessions: List<Session> = emptyList(),
    /** The folders of the hosts list; [Host.groupId] points here. */
    val hostGroups: List<Group> = emptyList(),
    /** The folders of the sessions list; [Session.groupId] points here. */
    val sessionGroups: List<Group> = emptyList(),
    /** The script library (ADR-0013). */
    val scripts: List<LibraryScript> = emptyList(),
    val defaultAppearance: TerminalAppearance = TerminalAppearance(),
    /** A field with a default: older documents read with the default settings. */
    val settings: AppSettings = AppSettings(),
) {
    /** The groups of [scope]'s list. */
    fun groups(scope: GroupScope): List<Group> = when (scope) {
        GroupScope.HOSTS -> hostGroups
        GroupScope.SESSIONS -> sessionGroups
    }

    /** This config with [groups] as [scope]'s groups. */
    fun withGroups(scope: GroupScope, groups: List<Group>): TitanConfig = when (scope) {
        GroupScope.HOSTS -> copy(hostGroups = groups)
        GroupScope.SESSIONS -> copy(sessionGroups = groups)
    }

    companion object {
        /**
         * 2: the snippets became the script library. 3: the shared groups split
         * into hosts groups and sessions groups. See [ConfigMigration].
         */
        const val CURRENT_VERSION: Int = 3
    }
}
