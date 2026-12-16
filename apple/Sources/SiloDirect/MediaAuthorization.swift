import Foundation

/// The credentials the bundle's gateway sends on a Direct plan's media requests and on a probe's request: the account bearer,
/// and any headers the app wants on stream requests. The app's own HTTP stack and player never carry them to a loopback URL.
///
/// An authorization lives as long as the route it was given to. After the app refreshes its token it calls
/// `updateAuthorization(_:_:)` with a new one; it takes effect on requests that start after the call.
public struct MediaAuthorization: Sendable {
    let bearer: String
    let streamHeaders: [String: String]?

    /// `streamHeaders` nil keeps the stream's current headers (on `openPlan`, the plan's own); an empty dictionary removes
    /// them. They go on stream requests only, never on subtitle or font requests or a probe.
    public init(bearer: String, streamHeaders: [String: String]? = nil) {
        self.bearer = bearer
        self.streamHeaders = streamHeaders
    }

    /// The JSON the C library takes. A value the library refuses comes back as `invalid_argument` from the call that took it.
    func json() throws -> String {
        struct Wire: Encodable {
            let bearer: String
            let stream_headers: [String: String]?
        }
        guard let data = try? JSONEncoder().encode(Wire(bearer: bearer, stream_headers: streamHeaders)) else {
            throw SiloDirectError(code: .invalidArgument)
        }
        return String(decoding: data, as: UTF8.self)
    }
}

// An authorization is a credential: no text a log, a debugger or `dump()` makes from it holds the bearer or a header value.
extension MediaAuthorization: CustomStringConvertible, CustomDebugStringConvertible, CustomReflectable {
    public var description: String { "MediaAuthorization([redacted])" }
    public var debugDescription: String { description }
    public var customMirror: Mirror { Mirror(self, children: [:], displayStyle: .struct) }
}
