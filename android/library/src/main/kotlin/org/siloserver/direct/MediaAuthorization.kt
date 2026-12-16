package org.siloserver.direct

import org.json.JSONObject

/**
 * The credentials the bundle's gateway sends on a Direct plan's media requests and on a probe's request: the account bearer,
 * and any headers the app wants on stream requests. The app's own HTTP stack and player never carry them to a loopback URL.
 *
 * An authorization lives as long as the route it was given to. After the app refreshes its token it calls
 * [SiloDirectClient.updateAuthorization] with a new one; it takes effect on requests that start after the call.
 *
 * [streamHeaders] null keeps the stream's current headers (on `openPlan`, the plan's own); an empty map removes them. They go
 * on stream requests only, never on subtitle or font requests or a probe.
 */
class MediaAuthorization(internal val bearer: String, internal val streamHeaders: Map<String, String>? = null) {
    /** The JSON the Go library takes. A value it refuses comes back as [ErrorCode.INVALID_ARGUMENT] from the call that took it. */
    internal fun toJson(): String = JSONObject().apply {
        put("bearer", bearer)
        streamHeaders?.let { put("stream_headers", JSONObject(it)) }
    }.toString()

    // An authorization is a credential: no text a log or a debugger makes from it holds the bearer or a header value.
    override fun toString(): String = "MediaAuthorization([redacted])"
}
