package org.siloserver.direct

import org.json.JSONArray
import org.json.JSONObject

// The typed form of the JSON shapes in contract/v1.schema.json. Each parser reads the fields the schema names and
// ignores the rest, so a field that a later contract version adds changes nothing here.

// The sets below grow: a later bundle can add a value. Each is an inline value over its wire text, so an app that branches on
// one needs an `else`, and an unknown value is still a value of its type.

/** The engine's state in [Status.engine]. */
@JvmInline
value class EngineState(val wire: String) {
    companion object {
        val OFF = EngineState("off")
        val STARTING = EngineState("starting")
        val ACTIVE = EngineState("active")
    }
}

/** What the bundle can reach now, in [Status.path]. */
@JvmInline
value class PathLabel(val wire: String) {
    companion object {
        val LOCAL = PathLabel("local")
        val DIRECT = PathLabel("direct")
        val REGULAR = PathLabel("regular")
    }
}

/** Why [Status.advice] is regular, or [EMPTY] when it is direct. */
@JvmInline
value class AdviceReason(val wire: String) {
    companion object {
        /** No reason: the advice is direct. */
        val EMPTY = AdviceReason("")
        val LOCAL_ROUTE = AdviceReason("local_route")
        val NOT_ENROLLED = AdviceReason("not_enrolled")
        val CAPABILITY_UNAVAILABLE = AdviceReason("capability_unavailable")
        val DEVICE_LIMIT = AdviceReason("device_limit")
        val SESSION_EXPIRED = AdviceReason("session_expired")
        val UDP_BLOCKED = AdviceReason("udp_blocked")
        val UDP_SLOW = AdviceReason("udp_slow")
        val DIRECT_UNAVAILABLE = AdviceReason("direct_unavailable")
        val PATH_UNCONFIRMED = AdviceReason("path_unconfirmed")
    }
}

/** A condition [Status.facts] lists while it holds. For the app's own UI and logs. */
@JvmInline
value class Fact(val wire: String) {
    companion object {
        val UDP_BLOCKED = Fact("udp_blocked")
        val UDP_SLOW = Fact("udp_slow")
        val DIRECT_UNAVAILABLE = Fact("direct_unavailable")

        /** The OS refused a send to the local network. */
        val LOCAL_NETWORK_DENIED = Fact("local_network_denied")
    }
}

/** Why a Direct plan stopped running directly, in the [Action.Replan] and [Action.StopDirectOnly] actions. */
@JvmInline
value class FailureReason(val wire: String) {
    companion object {
        val PATH_LOST = FailureReason("path_lost")
        val DIRECT_UNAVAILABLE = FailureReason("direct_unavailable")
        val NO_PATH = FailureReason("no_path")
        val UDP_SLOW = FailureReason("udp_slow")
    }
}

/** A route for one plan: [plan] is the playback plan JSON to play, with its URLs already rewritten for [executor]. */
@ConsistentCopyVisibility
data class PlanRoute internal constructor(
    val plan: String,
    val planId: String,
    /** `gateway`: play the URLs as they are, through the loopback gateway. `app`: the plan is regular; fetch it yourself. */
    val executor: Executor,
    /** The plan's own transport, for labeling what plays. */
    val mediaTransport: MediaTransport,
    /** Fetch with HTTP/1.1 only. Meaningful for an `app` plan. */
    val requireHttp11: Boolean,
    /** Names this open to the bundle. Opaque: apps hand the route back to `closePlan` and `updateAuthorization`. */
    internal val handle: String,
) {
    enum class Executor { GATEWAY, APP }

    // The plan holds the gateway's loopback URLs, which carry per-open secrets: no log line shows them.
    override fun toString(): String = "PlanRoute(planId=$planId, executor=$executor, mediaTransport=$mediaTransport)"
}

/** The one loopback URL of a speed probe. It serves one GET. */
@ConsistentCopyVisibility
data class ProbeRoute internal constructor(val url: String) {
    // The loopback URL carries a per-open secret: no log line shows it.
    override fun toString(): String = "ProbeRoute([redacted])"
}

/** A finished speed reading, as the app records it. [transport] is the JSON field `class`. */
data class Reading(
    val transport: Transport,
    val kbps: Long,
    val bytes: Long,
    val ms: Long,
    val startedUnixMs: Long,
    val lanes: Int,
    val source: Source,
    val protocol: HttpProtocol,
    val lowerBound: Boolean,
    /** The `regular_sample` action's sample ID when [source] is [Source.SAMPLE], else empty. */
    val sampleId: String = "",
) {
    enum class Transport(internal val wire: String) { DIRECT("direct"), REGULAR("regular") }

    enum class Source(internal val wire: String) { MANUAL("manual"), QUICK("quick"), SAMPLE("sample") }

    enum class HttpProtocol(internal val wire: String) { H1("h1"), H2("h2"), H3("h3") }

    internal fun toJson(): String = JSONObject()
        .put("class", transport.wire)
        .put("kbps", kbps)
        .put("bytes", bytes)
        .put("ms", ms)
        .put("started_unix_ms", startedUnixMs)
        .put("lanes", lanes)
        .put("source", source.wire)
        .put("protocol", protocol.wire)
        .put("lower_bound", lowerBound)
        .put("sample_id", sampleId)
        .toString()

    internal companion object {
        fun from(o: JSONObject) = Reading(
            transport = enumOf(o.getString("class")) { it.wire },
            kbps = o.getLong("kbps"),
            bytes = o.getLong("bytes"),
            ms = o.getLong("ms"),
            startedUnixMs = o.getLong("started_unix_ms"),
            lanes = o.getInt("lanes"),
            source = enumOf(o.getString("source")) { it.wire },
            protocol = enumOf(o.getString("protocol")) { it.wire },
            lowerBound = o.getBoolean("lower_bound"),
            sampleId = o.optString("sample_id", ""),
        )
    }
}

/** A reading with its age. */
@ConsistentCopyVisibility
data class ComparedReading internal constructor(val reading: Reading, val ageSeconds: Long)

/** The direct and regular readings side by side. A reading is null when none is held. */
@ConsistentCopyVisibility
data class Comparison internal constructor(
    val direct: ComparedReading?,
    val regular: ComparedReading?,
    val comparable: Boolean,
    val reason: String,
)

/**
 * Something the client needs the app to do. It stays in [Status.actions] until the call that answers it. Only the client makes
 * an action, so a field a later bundle adds breaks no app.
 */
sealed interface Action {
    val id: String
    val generation: Long

    /** Enroll the device: call the server's enrollment with [nodeKey] and [connectionPath], then `setTicket` or `enrollFailed` with [enrollId]. */
    @ConsistentCopyVisibility
    data class Enroll internal constructor(
        override val id: String,
        override val generation: Long,
        val enrollId: String,
        /** `missing`, `renew`, `invalid_token`, `connection_path_changed` or `key_rotated`. For the app's log; never send it to the server. */
        val reason: String,
        /** The public node key as the server's enrollment takes it: `nodekey:` and 64 lowercase hex digits. */
        val nodeKey: String,
        val connectionPath: ConnectionPath,
    ) : Action

    /** Fetch the capability document again and call `setCapability`. */
    @ConsistentCopyVisibility
    data class RefreshCapability internal constructor(
        override val id: String,
        override val generation: Long,
        /** The coordination operation the server refused: `register`, `netmap` or `signal`. For the app's log. */
        val operation: String,
        /** The HTTP status the server answered with. */
        val status: Int,
    ) : Action

    /** Replan [planId] with [mediaTransport] (regular from this bundle). */
    @ConsistentCopyVisibility
    data class Replan internal constructor(
        override val id: String,
        override val generation: Long,
        val planId: String,
        val mediaTransport: MediaTransport,
        val requireHttp11: Boolean,
        /** Never send it to the server. */
        val reason: FailureReason,
    ) : Action

    /** The device is direct-only and the direct path ended: stop playing [planId] and say so. */
    @ConsistentCopyVisibility
    data class StopDirectOnly internal constructor(
        override val id: String,
        override val generation: Long,
        val planId: String,
        val reason: FailureReason,
    ) : Action

    /** Fetch a short regular sample of [planId], then `recordReading` it with [sampleId]. */
    @ConsistentCopyVisibility
    data class RegularSample internal constructor(
        override val id: String,
        override val generation: Long,
        val sampleId: String,
        val planId: String,
        val maxBytes: Long,
        val maxMs: Long,
        val requireHttp11: Boolean,
    ) : Action

    /** The loopback port changed: call `openPlan` again for each of [planIds] and restart those plans. */
    @ConsistentCopyVisibility
    data class ReopenPlans internal constructor(override val id: String, override val generation: Long, val planIds: List<String>) : Action

    /** An action type that a later contract version adds. Skip it. */
    @ConsistentCopyVisibility
    data class Unknown internal constructor(override val id: String, override val generation: Long, val type: String) : Action
}

/** The answer of `mediaTransport()`: what to send in a start body, and whether to send a start at all. */
@ConsistentCopyVisibility
data class TransportAdvice internal constructor(
    /** The `media_transport` for the start body. */
    val mediaTransport: MediaTransport,
    /** Why a device that is not Direct is not; null when the advice is direct. */
    val reason: AdviceReason?,
    /**
     * True when a direct-only device found neither a Direct path nor a Local route: send no start or replan, tell the user that
     * Direct is unavailable and offer the switch to Automatic.
     */
    val stop: Boolean,
)

/** A snapshot of the client. [generation] rises with every change. */
@ConsistentCopyVisibility
data class Status internal constructor(
    val generation: Long,
    val engine: EngineState,
    /**
     * What the bundle can reach now. [advice] is what a start would get now, with no wait; they differ under low power,
     * `udp_slow`, `direct_unavailable` and a refusal.
     */
    val path: PathLabel,
    /** The `media_transport` for the next start. */
    val advice: MediaTransport,
    /** Empty, or why [advice] is regular. */
    val adviceReason: AdviceReason,
    /** The conditions that hold now. For the app's own UI and logs. */
    val facts: List<Fact>,
    val lowPower: Boolean,
    val actions: List<Action>,
) {
    /** This status without its [Action.Enroll] actions: the actions an app must not see while the node key they name is not stored. */
    internal fun withoutEnroll(): Status = copy(actions = actions.filterNot { it is Action.Enroll })
}

internal fun parsePlanRoute(json: String): PlanRoute = decoding {
    val o = JSONObject(json)
    PlanRoute(
        plan = o.getJSONObject("plan").toString(),
        planId = o.getString("plan_id"),
        // A value outside the set is a malformed route, not a plan to fetch yourself: the executor decides where credentials go.
        executor = when (o.getString("executor")) {
            "gateway" -> PlanRoute.Executor.GATEWAY
            "app" -> PlanRoute.Executor.APP
            else -> throw IllegalArgumentException("not an executor")
        },
        mediaTransport = enumOf(o.getString("media_transport")) { it.wire },
        requireHttp11 = o.getBoolean("require_http11"),
        handle = o.getString("handle"),
    )
}

internal fun parseTransportAdvice(json: String): TransportAdvice = decoding {
    val o = JSONObject(json)
    TransportAdvice(enumOf(o.getString("media_transport")) { it.wire }, o.optString("reason", "").takeIf { it.isNotEmpty() }?.let(::AdviceReason), o.getBoolean("stop"))
}

internal fun parseProbeRoute(json: String): ProbeRoute = decoding { ProbeRoute(JSONObject(json).getString("url")) }

internal fun parseComparison(json: String): Comparison = decoding {
    val o = JSONObject(json)
    fun compared(name: String): ComparedReading? =
        o.optJSONObject(name)?.let { ComparedReading(Reading.from(it), it.optLong("age_s", 0)) }
    Comparison(compared("direct"), compared("regular"), o.getBoolean("comparable"), o.optString("reason", ""))
}

internal fun parseStatus(json: String): Status = decoding {
    val o = JSONObject(json)
    Status(
        generation = o.getLong("generation"),
        engine = EngineState(o.getString("engine")),
        path = PathLabel(o.getString("path")),
        advice = enumOf(o.getString("advice")) { it.wire },
        adviceReason = AdviceReason(o.optString("advice_reason", "")),
        facts = o.optJSONArray("facts").strings().map { Fact(it) },
        lowPower = o.optBoolean("low_power", false),
        actions = o.optJSONArray("actions")?.let { list -> (0 until list.length()).map { parseAction(list.getJSONObject(it)) } } ?: emptyList(),
    )
}

private fun parseAction(o: JSONObject): Action {
    val id = o.getString("id")
    val generation = o.getLong("generation")
    return when (val type = o.getString("type")) {
        "enroll" -> Action.Enroll(id, generation, o.getString("enroll_id"), o.getString("reason"), o.getString("node_key"), enumOf<ConnectionPath>(o.getString("connection_path")) { it.wire })
        "refresh_capability" -> Action.RefreshCapability(id, generation, o.getString("operation"), o.getInt("status"))
        "replan" -> Action.Replan(
            id, generation, o.getString("plan_id"), enumOf<MediaTransport>(o.getString("media_transport")) { it.wire }, o.getBoolean("require_http11"), FailureReason(o.getString("reason")),
        )
        "stop_direct_only" -> Action.StopDirectOnly(id, generation, o.getString("plan_id"), FailureReason(o.getString("reason")))
        "regular_sample" -> Action.RegularSample(
            id, generation, o.getString("sample_id"), o.getString("plan_id"), o.getLong("max_bytes"), o.getLong("max_ms"), o.getBoolean("require_http11"),
        )
        "reopen_plans" -> Action.ReopenPlans(id, generation, o.getJSONArray("plan_ids").strings())
        else -> Action.Unknown(id, generation, type)
    }
}

/** The value of enum [E] whose wire text is [wire]; a value outside the set is a malformed document. */
private inline fun <reified E : Enum<E>> enumOf(wire: String, wireOf: (E) -> String): E =
    enumValues<E>().firstOrNull { wireOf(it) == wire } ?: throw IllegalArgumentException("not a value of ${E::class.java.simpleName}")

private fun JSONArray?.strings(): List<String> = this?.let { list -> (0 until list.length()).map { list.getString(it) } } ?: emptyList()
