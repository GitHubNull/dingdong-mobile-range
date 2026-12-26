import Foundation
#if canImport(FoundationNetworking)
import FoundationNetworking
#endif

public typealias WebSocketMessage = URLSessionWebSocketTask.Message

/// URLSessionWebSocketTask 轻量封装：connect / 文本与二进制发送 / 单帧接收或循环接收 / 优雅关闭。
public final class WebSocketClient {
    private let task: URLSessionWebSocketTask
    private let lock = NSLock()
    private var started = false
    private var closed = false
    private var receiveLoopTask: Task<Void, Never>?

    internal init(task: URLSessionWebSocketTask) {
        self.task = task
    }

    /// 建立连接并用一次 ping 等待握手完成（避免仅 resume 就误判已连通）。
    public func connect() async throws {
        startIfNeeded()
        try await withCheckedThrowingContinuation { (continuation: CheckedContinuation<Void, Error>) in
            task.sendPing { error in
                if let error = error {
                    continuation.resume(throwing: error)
                } else {
                    continuation.resume()
                }
            }
        }
    }

    public func send(text: String) async throws {
        startIfNeeded()
        try await task.send(.string(text))
    }

    public func send(data: Data) async throws {
        startIfNeeded()
        try await task.send(.data(data))
    }

    /// 读取下一帧；同时只能有一个消费者调用 receive() 或 startReceiveLoop。
    public func receive() async throws -> WebSocketMessage {
        startIfNeeded()
        return try await task.receive()
    }

    /// 后台循环接收回调。调用 close() 会取消循环并触发 WebSocket close 帧。
    public func startReceiveLoop(
        onMessage: @escaping (Result<WebSocketMessage, Error>) -> Void
    ) {
        lock.lock()
        guard receiveLoopTask == nil, !closed else {
            lock.unlock()
            return
        }
        started = true
        let socketTask = task
        let loop = Task {
            while !Task.isCancelled {
                do {
                    let message = try await socketTask.receive()
                    if Task.isCancelled { break }
                    onMessage(.success(message))
                } catch {
                    if !Task.isCancelled {
                        onMessage(.failure(error))
                    }
                    break
                }
            }
        }
        receiveLoopTask = loop
        task.resume()
        lock.unlock()
    }

    public func close(
        code: URLSessionWebSocketTask.CloseCode = .normalClosure,
        reason: Data? = nil
    ) {
        lock.lock()
        guard !closed else {
            lock.unlock()
            return
        }
        closed = true
        let loop = receiveLoopTask
        receiveLoopTask = nil
        lock.unlock()

        loop?.cancel()
        task.cancel(with: code, reason: reason)
    }

    private func startIfNeeded() {
        lock.lock()
        let shouldStart = !started && !closed
        started = true
        lock.unlock()
        if shouldStart {
            task.resume()
        }
    }

    deinit {
        receiveLoopTask?.cancel()
        task.cancel()
    }
}
