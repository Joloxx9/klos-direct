package org.siloserver.direct

import org.json.JSONException
import org.json.JSONObject
import kotlin.coroutines.cancellation.CancellationException

/**
 * What a failed call asks the app to do. A later bundle can add a code, so branch on it with an `else`: a code this version
 * has no constant for is a valid [ErrorCode] too.
 */
@JvmInline
value class ErrorCode(val wire: String) {
    companion object {
        /** The answer or action named is no longer current. Read [SiloDirectClient.status] and act on what it lists. */
        val STALE = ErrorCode("stale")

        /** The client is closed. */
        val CLOSED = ErrorCode("closed")

        /** The plan cannot be carried on the direct path. Unless the Local route is active, the action that recovers it is in [SiloDirectClient.status]. */
        val PLAN_NOT_RUNNABLE = ErrorCode("plan_not_runnable")

        /** An argument is malformed. */
        val INVALID_ARGUMENT = ErrorCode("invalid_argument")

        /** No direct path became ready in time. */
        val NOT_READY = ErrorCode("not_ready")

        /** Anything else. */
        val INTERNAL = ErrorCode("internal")

        /** The codes this package knows. Only these keep the detail that the native error carries. */
        internal val known = setOf("stale", "closed", "plan_not_runnable", "invalid_argument", "not_ready", "internal")
    }
}

/**
 * A call failed. [code] says what to do; [detail] is text for a log. A detail never holds a header value, a token or
 * a URL query. The exception keeps no cause: a raw cause could carry the text that [detail] leaves out.
 */
class SiloDirectException(val code: ErrorCode, val detail: String? = null) :
    Exception(if (detail == null) code.wire else "${code.wire}: $detail")

/** `^[a-z][a-z0-9_]{0,63}$` */
private val codeShape = Regex("[a-z][a-z0-9_]{0,63}")

/**
 * What a call throws for an exception of the Go library. gomobile gives the Go error's text as the message, and that text is
 * JSON, `{"code":"<code>","detail":"<detail>"}`, with no detail member when there is none.
 *
 * A known code keeps its detail, which the Go side has redacted. An unknown code in the shape of a code keeps only the code,
 * because a well-formed code does not vouch for its detail. Text that is not that JSON is INTERNAL with no detail, because it
 * could name a URL. The code `cancelled` is the Go side's answer to a cancelled call, so it is Kotlin's [CancellationException].
 */
internal fun Throwable.asDirect(): Exception {
    if (this is SiloDirectException || this is CancellationException) return this as Exception
    val parsed = try {
        JSONObject(message.orEmpty())
    } catch (e: JSONException) {
        return SiloDirectException(ErrorCode.INTERNAL)
    }
    val code = parsed.opt("code") as? String ?: return SiloDirectException(ErrorCode.INTERNAL)
    return when {
        code == "cancelled" -> CancellationException("cancelled")
        code in ErrorCode.known -> SiloDirectException(ErrorCode(code), (parsed.opt("detail") as? String)?.ifEmpty { null })
        codeShape.matches(code) -> SiloDirectException(ErrorCode(code))
        else -> SiloDirectException(ErrorCode.INTERNAL)
    }
}

/** Reads what the Go library returned: a failure to read it is INTERNAL with no detail and no cause. */
internal inline fun <T> decoding(block: () -> T): T = try {
    block()
} catch (e: SiloDirectException) {
    throw e
} catch (e: Exception) {
    throw SiloDirectException(ErrorCode.INTERNAL)
}
