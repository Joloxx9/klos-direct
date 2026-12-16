import Foundation

// The typed form of the JSON shapes in contract/v1.schema.json. Each decoder reads the fields the schema names and ignores
// the rest, so a field that a later contract version adds changes nothing here.

/// A connection path setting of the device.
public enum ConnectionPath: String, Sendable {
    case automatic
    case directOnly = "direct_only"
}

/// What the user is about to do.
public enum Intent: String, Sendable {
    case detail
    case play
}

/// The `media_transport` value of a playback start.
public enum MediaTransport: String, Sendable {
    case direct
    case regular
}

// The sets below grow: a later bundle can add a value. Each is a struct over its wire text, so an app that switches over one
// needs a `default`, and an unknown value is still a value of its type.

/// The engine's state in `Status.engine`.
public struct EngineState: RawRepresentable, Hashable, Sendable {
    public let rawValue: String
    public init(rawValue: String) { self.rawValue = rawValue }
    public static let off = EngineState(rawValue: "off")
    public static let starting = EngineState(rawValue: "starting")
    public static let active = EngineState(rawValue: "active")
}

/// What the bundle can reach now, in `Status.path`.
public struct PathLabel: RawRepresentable, Hashable, Sendable {
    public let rawValue: String
    public init(rawValue: String) { self.rawValue = rawValue }
    public static let local = PathLabel(rawValue: "local")
    public static let direct = PathLabel(rawValue: "direct")
    public static let regular = PathLabel(rawValue: "regular")
}

/// Why `Status.advice` is regular, or empty when it is direct.
public struct AdviceReason: RawRepresentable, Hashable, Sendable {
    public let rawValue: String
    public init(rawValue: String) { self.rawValue = rawValue }
    /// No reason: the advice is direct.
    public static let empty = AdviceReason(rawValue: "")
    public static let localRoute = AdviceReason(rawValue: "local_route")
    public static let notEnrolled = AdviceReason(rawValue: "not_enrolled")
    public static let capabilityUnavailable = AdviceReason(rawValue: "capability_unavailable")
    public static let deviceLimit = AdviceReason(rawValue: "device_limit")
    public static let sessionExpired = AdviceReason(rawValue: "session_expired")
    public static let udpBlocked = AdviceReason(rawValue: "udp_blocked")
    public static let udpSlow = AdviceReason(rawValue: "udp_slow")
    public static let directUnavailable = AdviceReason(rawValue: "direct_unavailable")
    public static let pathUnconfirmed = AdviceReason(rawValue: "path_unconfirmed")
}

/// The answer of `mediaTransport()`: what to send in a start body, and whether to send a start at all.
public struct TransportAdvice: Sendable, Equatable {
    /// The `media_transport` for the start body.
    public let mediaTransport: MediaTransport
    /// Why a device that is not Direct is not; nil when the advice is direct.
    public let reason: AdviceReason?
    /// True when a direct-only device found neither a Direct path nor a Local route: send no start or replan, tell the user that
    /// Direct is unavailable and offer the switch to Automatic.
    public let stop: Bool
}

extension TransportAdvice: Decodable {
    private enum Key: String, CodingKey { case mediaTransport = "media_transport", reason, stop }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Key.self)
        let text = try c.decode(String.self, forKey: .mediaTransport)
        guard let transport = MediaTransport(rawValue: text) else {
            throw DecodingError.dataCorruptedError(forKey: .mediaTransport, in: c, debugDescription: "not a media transport")
        }
        mediaTransport = transport
        reason = try c.decodeIfPresent(String.self, forKey: .reason).flatMap { $0.isEmpty ? nil : AdviceReason(rawValue: $0) }
        stop = try c.decode(Bool.self, forKey: .stop)
    }
}

/// A condition `Status.facts` lists while it holds. For the app's own UI and logs.
public struct Fact: RawRepresentable, Hashable, Sendable {
    public let rawValue: String
    public init(rawValue: String) { self.rawValue = rawValue }
    public static let udpBlocked = Fact(rawValue: "udp_blocked")
    public static let udpSlow = Fact(rawValue: "udp_slow")
    public static let directUnavailable = Fact(rawValue: "direct_unavailable")
    /// Android only: the OS refused a send to the local network. Apple never reports it.
    public static let localNetworkDenied = Fact(rawValue: "local_network_denied")
}

/// Why a Direct plan stopped running directly, in the `replan` and `stopDirectOnly` actions.
public struct FailureReason: RawRepresentable, Hashable, Sendable {
    public let rawValue: String
    public init(rawValue: String) { self.rawValue = rawValue }
    public static let pathLost = FailureReason(rawValue: "path_lost")
    public static let directUnavailable = FailureReason(rawValue: "direct_unavailable")
    public static let noPath = FailureReason(rawValue: "no_path")
    public static let udpSlow = FailureReason(rawValue: "udp_slow")
}

/// A route for one plan.
public struct PlanRoute: Sendable {
    public enum Executor: String, Sendable {
        /// Play the plan's URLs as they are, through the loopback gateway.
        case gateway
        /// The plan is regular: fetch it yourself.
        case app
    }

    /// The playback plan JSON to play, with its URLs already rewritten for `executor`.
    public let plan: Data
    public let planID: String
    public let executor: Executor
    /// The plan's own transport, for labeling what plays: `direct` or `regular`.
    public let mediaTransport: MediaTransport
    /// Fetch with HTTP/1.1 only. Meaningful for an `app` plan.
    public let requireHTTP11: Bool
    /// Names this open to the bundle. Opaque: apps hand the route back to `closePlan` and `updateAuthorization`.
    @_spi(Testing) public let handle: String

    @_spi(Testing) public init(plan: Data, planID: String, executor: Executor, mediaTransport: MediaTransport, requireHTTP11: Bool, handle: String) {
        self.plan = plan
        self.planID = planID
        self.executor = executor
        self.mediaTransport = mediaTransport
        self.requireHTTP11 = requireHTTP11
        self.handle = handle
    }
}

/// The one loopback URL of a speed probe. It serves one GET.
public struct ProbeRoute: Sendable {
    public let url: URL

    @_spi(Testing) public init(url: URL) { self.url = url }
}

// A loopback URL and a plan carry the gateway's per-open secrets, so a log line or a debugger shows neither.
extension PlanRoute: CustomStringConvertible, CustomDebugStringConvertible, CustomReflectable {
    public var description: String { "PlanRoute(planID: \(planID), executor: \(executor.rawValue), mediaTransport: \(mediaTransport.rawValue))" }
    public var debugDescription: String { description }
    public var customMirror: Mirror { Mirror(self, children: [:], displayStyle: .struct) }
}

extension ProbeRoute: CustomStringConvertible, CustomDebugStringConvertible, CustomReflectable {
    public var description: String { "ProbeRoute([redacted])" }
    public var debugDescription: String { description }
    public var customMirror: Mirror { Mirror(self, children: [:], displayStyle: .struct) }
}

/// A finished speed reading. `transport` is the JSON field `class`.
public struct Reading: Sendable, Equatable {
    public enum Transport: String, Codable, Sendable { case direct, regular }
    public enum Source: String, Codable, Sendable { case manual, quick, sample }
    public enum HTTPProtocol: String, Codable, Sendable { case h1, h2, h3 }

    public var transport: Transport
    public var kbps: Int64
    public var bytes: Int64
    public var ms: Int64
    public var startedUnixMs: Int64
    public var lanes: Int
    public var source: Source
    public var httpProtocol: HTTPProtocol
    public var lowerBound: Bool
    /// The `regularSample` action's sample ID when `source` is `.sample`, else empty.
    public var sampleID: String

    public init(transport: Transport, kbps: Int64, bytes: Int64, ms: Int64, startedUnixMs: Int64, lanes: Int, source: Source, httpProtocol: HTTPProtocol, lowerBound: Bool, sampleID: String = "") {
        self.transport = transport
        self.kbps = kbps
        self.bytes = bytes
        self.ms = ms
        self.startedUnixMs = startedUnixMs
        self.lanes = lanes
        self.source = source
        self.httpProtocol = httpProtocol
        self.lowerBound = lowerBound
        self.sampleID = sampleID
    }
}

extension Reading: Codable {
    private enum Key: String, CodingKey {
        case transport = "class", kbps, bytes, ms, startedUnixMs = "started_unix_ms", lanes, source, httpProtocol = "protocol", lowerBound = "lower_bound", sampleID = "sample_id"
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: Key.self)
        self.init(
            transport: try c.decode(Transport.self, forKey: .transport),
            kbps: try c.decode(Int64.self, forKey: .kbps),
            bytes: try c.decode(Int64.self, forKey: .bytes),
            ms: try c.decode(Int64.self, forKey: .ms),
            startedUnixMs: try c.decode(Int64.self, forKey: .startedUnixMs),
            lanes: try c.decode(Int.self, forKey: .lanes),
            source: try c.decode(Source.self, forKey: .source),
            httpProtocol: try c.decode(HTTPProtocol.self, forKey: .httpProtocol),
            lowerBound: try c.decode(Bool.self, forKey: .lowerBound),
            sampleID: try c.decodeIfPresent(String.self, forKey: .sampleID) ?? ""
        )
    }

    public func encode(to encoder: Encoder) throws {
        var c = encoder.container(keyedBy: Key.self)
        try c.encode(transport, forKey: .transport)
        try c.encode(kbps, forKey: .kbps)
        try c.encode(bytes, forKey: .bytes)
        try c.encode(ms, forKey: .ms)
        try c.encode(startedUnixMs, forKey: .startedUnixMs)
        try c.encode(lanes, forKey: .lanes)
        try c.encode(source, forKey: .source)
        try c.encode(httpProtocol, forKey: .httpProtocol)
        try c.encode(lowerBound, forKey: .lowerBound)
        try c.encode(sampleID, forKey: .sampleID)
    }
}

/// A reading with its age.
public struct ComparedReading: Sendable, Equatable {
    public let reading: Reading
    public let ageSeconds: Int64
}

/// The direct and regular readings side by side. A reading is nil when none is held.
public struct Comparison: Sendable, Equatable {
    public let direct: ComparedReading?
    public let regular: ComparedReading?
    public let comparable: Bool
    public let reason: String
}

/// Something the client needs the app to do. It stays in `Status.actions` until the call that answers it. Each case carries one
/// struct, so a field a later bundle adds breaks no pattern match.
public enum Action: Sendable, Equatable {
    case enroll(Enroll)
    case refreshCapability(RefreshCapability)
    case replan(Replan)
    case stopDirectOnly(StopDirectOnly)
    case regularSample(RegularSample)
    case reopenPlans(ReopenPlans)
    /// An action type that a later contract version adds. Skip it.
    case unknown(UnknownAction)

    public var id: String {
        switch self {
        case .enroll(let a): return a.id
        case .refreshCapability(let a): return a.id
        case .replan(let a): return a.id
        case .stopDirectOnly(let a): return a.id
        case .regularSample(let a): return a.id
        case .reopenPlans(let a): return a.id
        case .unknown(let a): return a.id
        }
    }
}

/// Enroll the device: call the server's enrollment with `nodeKey` and `connectionPath`, then `setTicket` or `enrollFailed` with
/// `enrollID`.
public struct Enroll: Sendable, Equatable {
    public let id: String
    public let generation: Int64
    public let enrollID: String
    /// `missing`, `renew`, `invalid_token`, `connection_path_changed` or `key_rotated`. For the app's log; never send it to the
    /// server.
    public let reason: String
    /// The public key as the server's enrollment takes it.
    public let nodeKey: String
    public let connectionPath: ConnectionPath
}

/// Fetch the capability document again and call `setCapability`.
public struct RefreshCapability: Sendable, Equatable {
    public let id: String
    public let generation: Int64
    /// The coordination operation the server refused: `register`, `netmap` or `signal`. For the app's log.
    public let operation: String
    /// The HTTP status the server answered with.
    public let status: Int
}

/// Replan `planID` with the transport it names (`media_transport`; regular from this bundle). Never send `reason` to the
/// server.
public struct Replan: Sendable, Equatable {
    public let id: String
    public let generation: Int64
    public let planID: String
    public let mediaTransport: MediaTransport
    public let requireHTTP11: Bool
    public let reason: FailureReason
}

/// The device is direct-only and the direct path ended: stop playing `planID` and say so.
public struct StopDirectOnly: Sendable, Equatable {
    public let id: String
    public let generation: Int64
    public let planID: String
    public let reason: FailureReason
}

/// Fetch a short regular sample of `planID`, then `recordReading` it with `sampleID`.
public struct RegularSample: Sendable, Equatable {
    public let id: String
    public let generation: Int64
    public let sampleID: String
    public let planID: String
    public let maxBytes: Int64
    public let maxMs: Int64
    public let requireHTTP11: Bool
}

/// The loopback port changed: call `openPlan` again for each of `planIDs` and restart those plans.
public struct ReopenPlans: Sendable, Equatable {
    public let id: String
    public let generation: Int64
    public let planIDs: [String]
}

/// An action of a type that a later contract version adds.
public struct UnknownAction: Sendable, Equatable {
    public let id: String
    public let generation: Int64
    public let type: String
}

/// A snapshot of the client. `generation` rises with every change.
public struct Status: Sendable, Equatable {
    public let generation: Int64
    public let engine: EngineState
    /// What the bundle can reach now. `advice` is what a start would get now, with no wait; they differ under low power,
    /// `udp_slow`, `direct_unavailable` and a refusal.
    public let path: PathLabel
    /// The `media_transport` for the next start.
    public let advice: MediaTransport
    /// Empty, or why `advice` is regular.
    public let adviceReason: AdviceReason
    /// The conditions that hold now. For the app's own UI and logs.
    public let facts: [Fact]
    public let lowPower: Bool
    public let actions: [Action]

    /// This status without its `enroll` actions: the actions an app must not see while the node key they name is not stored.
    func withoutEnroll() -> Status {
        Status(generation: generation, engine: engine, path: path, advice: advice, adviceReason: adviceReason, facts: facts, lowPower: lowPower,
               actions: actions.filter { if case .enroll = $0 { return false } else { return true } })
    }
}

// MARK: Decoding

private struct AnyKey: CodingKey {
    var stringValue: String
    var intValue: Int? { nil }
    init(_ value: String) { stringValue = value }
    init?(stringValue: String) { self.stringValue = stringValue }
    init?(intValue: Int) { nil }
}

extension Action: Decodable {
    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: AnyKey.self)
        func string(_ key: String) throws -> String { try c.decode(String.self, forKey: AnyKey(key)) }
        func int(_ key: String) throws -> Int64 { try c.decode(Int64.self, forKey: AnyKey(key)) }
        func bool(_ key: String) throws -> Bool { try c.decode(Bool.self, forKey: AnyKey(key)) }
        // A set the app writes, or the schema closes, is an enum: a value outside it is a malformed document.
        func closed<E: RawRepresentable>(_ type: E.Type, _ key: String) throws -> E where E.RawValue == String {
            let text = try string(key)
            guard let value = E(rawValue: text) else {
                throw DecodingError.dataCorruptedError(forKey: AnyKey(key), in: c, debugDescription: "not a value of \(type)")
            }
            return value
        }
        let id = try string("id")
        let generation = try int("generation")
        let type = try string("type")
        switch type {
        case "enroll":
            self = .enroll(Enroll(id: id, generation: generation, enrollID: try string("enroll_id"), reason: try string("reason"), nodeKey: try string("node_key"), connectionPath: try closed(ConnectionPath.self, "connection_path")))
        case "refresh_capability":
            self = .refreshCapability(RefreshCapability(id: id, generation: generation, operation: try string("operation"), status: Int(try int("status"))))
        case "replan":
            self = .replan(Replan(id: id, generation: generation, planID: try string("plan_id"), mediaTransport: try closed(MediaTransport.self, "media_transport"), requireHTTP11: try bool("require_http11"), reason: FailureReason(rawValue: try string("reason"))))
        case "stop_direct_only":
            self = .stopDirectOnly(StopDirectOnly(id: id, generation: generation, planID: try string("plan_id"), reason: FailureReason(rawValue: try string("reason"))))
        case "regular_sample":
            self = .regularSample(RegularSample(id: id, generation: generation, sampleID: try string("sample_id"), planID: try string("plan_id"), maxBytes: try int("max_bytes"), maxMs: try int("max_ms"), requireHTTP11: try bool("require_http11")))
        case "reopen_plans":
            self = .reopenPlans(ReopenPlans(id: id, generation: generation, planIDs: try c.decode([String].self, forKey: AnyKey("plan_ids"))))
        default:
            self = .unknown(UnknownAction(id: id, generation: generation, type: type))
        }
    }
}

extension Status: Decodable {
    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: AnyKey.self)
        let advice = try c.decode(String.self, forKey: AnyKey("advice"))
        guard let transport = MediaTransport(rawValue: advice) else {
            throw DecodingError.dataCorruptedError(forKey: AnyKey("advice"), in: c, debugDescription: "not a media transport")
        }
        self.init(
            generation: try c.decode(Int64.self, forKey: AnyKey("generation")),
            engine: EngineState(rawValue: try c.decode(String.self, forKey: AnyKey("engine"))),
            path: PathLabel(rawValue: try c.decode(String.self, forKey: AnyKey("path"))),
            advice: transport,
            adviceReason: AdviceReason(rawValue: try c.decodeIfPresent(String.self, forKey: AnyKey("advice_reason")) ?? ""),
            facts: (try c.decodeIfPresent([String].self, forKey: AnyKey("facts")) ?? []).map(Fact.init(rawValue:)),
            lowPower: try c.decodeIfPresent(Bool.self, forKey: AnyKey("low_power")) ?? false,
            actions: try c.decodeIfPresent([Action].self, forKey: AnyKey("actions")) ?? []
        )
    }
}

extension Comparison: Decodable {
    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: AnyKey.self)
        func compared(_ key: String) throws -> ComparedReading? {
            guard c.contains(AnyKey(key)) else { return nil }
            let reading = try c.decode(Reading.self, forKey: AnyKey(key))
            let age = try c.nestedContainer(keyedBy: AnyKey.self, forKey: AnyKey(key)).decodeIfPresent(Int64.self, forKey: AnyKey("age_s")) ?? 0
            return ComparedReading(reading: reading, ageSeconds: age)
        }
        self.init(
            direct: try compared("direct"),
            regular: try compared("regular"),
            comparable: try c.decode(Bool.self, forKey: AnyKey("comparable")),
            reason: try c.decodeIfPresent(String.self, forKey: AnyKey("reason")) ?? ""
        )
    }
}

enum Wire {
    static func decode<T: Decodable>(_ type: T.Type, from text: String) throws -> T {
        do {
            return try JSONDecoder().decode(type, from: Data(text.utf8))
        } catch {
            throw SiloDirectError(code: .internal)
        }
    }

    static func planRoute(from text: String) throws -> PlanRoute {
        guard let object = try? JSONSerialization.jsonObject(with: Data(text.utf8)) as? [String: Any],
              let plan = object["plan"], JSONSerialization.isValidJSONObject(plan),
              let planID = object["plan_id"] as? String,
              let executor = (object["executor"] as? String).flatMap(PlanRoute.Executor.init(rawValue:)),
              let transport = (object["media_transport"] as? String).flatMap(MediaTransport.init(rawValue:)),
              let http11 = object["require_http11"] as? Bool,
              let handle = object["handle"] as? String, !handle.isEmpty,
              let data = try? JSONSerialization.data(withJSONObject: plan)
        else { throw SiloDirectError(code: .internal) }
        return PlanRoute(plan: data, planID: planID, executor: executor, mediaTransport: transport, requireHTTP11: http11, handle: handle)
    }

    /// The handle of a staged plan's JSON, when it has one, so a plan that cannot be decoded can still be discarded.
    static func handle(in text: String) -> String? {
        guard let object = try? JSONSerialization.jsonObject(with: Data(text.utf8)) as? [String: Any],
              let handle = object["handle"] as? String, !handle.isEmpty
        else { return nil }
        return handle
    }

    static func probeRoute(from text: String) throws -> ProbeRoute {
        struct Probe: Decodable { let url: String }
        guard let url = URL(string: try decode(Probe.self, from: text).url) else {
            throw SiloDirectError(code: .internal)
        }
        return ProbeRoute(url: url)
    }
}
