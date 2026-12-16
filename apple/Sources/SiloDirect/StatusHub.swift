import Foundation

/// The newest status of one client, and the streams that follow it.
///
/// Every status read publishes here: the wait thread, `status()` and `close()` read the C library's status and publish it, and
/// their reads and publishes interleave. A status that is older than the newest, or equal to it, is dropped, so a stream
/// yields each change once and never goes back. A subscriber gets the newest status first, then each change; a slow one skips
/// to the newest. `finish()` ends every stream after the status it holds.
final class StatusHub: @unchecked Sendable {
    private let lock = NSLock()
    private var latest: Status?
    private var finished = false
    private var nextID: UInt64 = 0
    private var subscribers: [UInt64: AsyncStream<Status>.Continuation] = [:]

    func publish(_ status: Status) {
        lock.lock()
        defer { lock.unlock() }
        guard !finished else { return }
        if let current = latest, status.generation < current.generation || status == current { return }
        latest = status
        // Yielding under the lock keeps every subscriber's statuses in publish order. A yield never runs a termination handler.
        for continuation in subscribers.values { continuation.yield(status) }
    }

    func subscribe() -> AsyncStream<Status> {
        let (stream, continuation) = AsyncStream.makeStream(of: Status.self, bufferingPolicy: .bufferingNewest(1))
        lock.lock()
        if let latest { continuation.yield(latest) }
        if finished {
            lock.unlock()
            continuation.finish()
            return stream
        }
        nextID += 1
        let id = nextID
        subscribers[id] = continuation
        continuation.onTermination = { [weak self] _ in self?.remove(id) }
        lock.unlock()
        return stream
    }

    /// Ends every stream, now and for each later subscriber, after the newest status.
    func finish() {
        lock.lock()
        finished = true
        let ending = Array(subscribers.values)
        subscribers.removeAll()
        lock.unlock()
        // A finish runs the termination handler, which takes the lock.
        for continuation in ending { continuation.finish() }
    }

    private func remove(_ id: UInt64) {
        lock.lock()
        subscribers[id] = nil
        lock.unlock()
    }
}
