import Foundation

enum ReelmarkAPIError: LocalizedError {
    case invalidURL
    case httpError(statusCode: Int, message: String)
    case network(Error)

    var statusCode: Int? {
        if case let .httpError(code, _) = self { return code }
        return nil
    }

    var isUnauthorized: Bool {
        statusCode == 401
    }

    var errorDescription: String? {
        switch self {
        case .invalidURL:
            return "服务器地址格式无效"
        case let .httpError(_, message):
            return message
        case let .network(error):
            return error.localizedDescription
        }
    }
}

final class ReelmarkClient {
    static let maxTimeoutRetries = 3

    let normalizedBaseUrl: String
    private let tokenProvider: () -> String
    private let session: URLSession
    private let encoder = JSONEncoder()
    private let decoder = JSONDecoder()

    init(baseUrl: String, tokenProvider: @escaping () -> String) {
        self.normalizedBaseUrl = normalizeServerUrl(baseUrl)
        self.tokenProvider = tokenProvider

        let config = URLSessionConfiguration.default
        config.timeoutIntervalForRequest = 15
        config.timeoutIntervalForResource = 30
        config.waitsForConnectivity = false
        self.session = URLSession(configuration: config)
    }

    func streamUrl(mediaId: Int64) -> URL? {
        URL(string: "\(normalizedBaseUrl)/api/v1/media/\(mediaId)/stream?compat=apple")
    }

    func hlsUrl(mediaId: Int64, profile: String) -> URL? {
        URL(string: "\(normalizedBaseUrl)/api/v1/media/\(mediaId)/hls/\(profile)/index.m3u8")
    }

    func authHeaders() -> [String: String] {
        var headers: [String: String] = ["User-Agent": "Reelmark-iOS"]
        let tok = tokenProvider().trimmingCharacters(in: .whitespacesAndNewlines)
        if !tok.isEmpty {
            headers["Authorization"] = "Bearer \(tok)"
        }
        return headers
    }

    func request<Response: Decodable>(
        method: String = "GET",
        path: String,
        queryItems: [URLQueryItem] = [],
        body: Encodable? = nil
    ) async throws -> Response {
        guard !normalizedBaseUrl.isEmpty,
              var components = URLComponents(string: "\(normalizedBaseUrl)/\(path.trimmingCharacters(in: CharacterSet(charactersIn: "/")))")
        else {
            throw ReelmarkAPIError.invalidURL
        }
        if !queryItems.isEmpty {
            components.queryItems = queryItems
        }
        guard let url = components.url else {
            throw ReelmarkAPIError.invalidURL
        }

        var req = URLRequest(url: url)
        req.httpMethod = method
        req.setValue("application/json", forHTTPHeaderField: "Accept")

        let tok = tokenProvider().trimmingCharacters(in: .whitespacesAndNewlines)
        if !tok.isEmpty {
            req.setValue("Bearer \(tok)", forHTTPHeaderField: "Authorization")
        }

        if let body = body {
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.httpBody = try encoder.encode(AnyEncodable(body))
        }

        let canRetry = method.uppercased() == "GET" || method.uppercased() == "HEAD"
        let maxRetries = canRetry ? ReelmarkClient.maxTimeoutRetries : 0

        var data = Data()
        var response: URLResponse?
        var lastError: Error?

        for attempt in 0 ... maxRetries {
            do {
                let (d, resp) = try await session.data(for: req)
                if let http = resp as? HTTPURLResponse,
                   canRetry,
                   [408, 502, 503, 504].contains(http.statusCode),
                   attempt < maxRetries
                {
                    let backoffNs = UInt64(min(2000, 200 * (attempt + 1))) * 1_000_000
                    try? await Task.sleep(nanoseconds: backoffNs)
                    continue
                }
                data = d
                response = resp
                lastError = nil
                break
            } catch {
                lastError = error
                if attempt >= maxRetries { break }
                let backoffNs = UInt64(min(2000, 200 * (attempt + 1))) * 1_000_000
                try? await Task.sleep(nanoseconds: backoffNs)
            }
        }

        if let lastError = lastError {
            throw ReelmarkAPIError.network(lastError)
        }

        guard let http = response as? HTTPURLResponse else {
            throw ReelmarkAPIError.httpError(statusCode: -1, message: "无效的服务器响应")
        }

        guard (200 ..< 300).contains(http.statusCode) else {
            if let parsed = try? decoder.decode(ApiErrorBody.self, from: data) {
                if let msg = parsed.error, !msg.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    throw ReelmarkAPIError.httpError(statusCode: http.statusCode, message: msg)
                }
                if let errs = parsed.errors {
                    let joined = errs.map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }.filter { !$0.isEmpty }.joined(separator: "；")
                    if !joined.isEmpty {
                        throw ReelmarkAPIError.httpError(statusCode: http.statusCode, message: joined)
                    }
                }
            }
            throw ReelmarkAPIError.httpError(statusCode: http.statusCode, message: "HTTP \(http.statusCode)")
        }

        if data.isEmpty, let emptyOk = SimpleOkResponseEmpty() as? Response {
            return emptyOk
        }

        return try decoder.decode(Response.self, from: data)
    }

    func formatError(_ error: Error) -> String {
        if let apiErr = error as? ReelmarkAPIError {
            return apiErr.localizedDescription
        }
        return error.localizedDescription
    }
}

private struct SimpleOkResponseEmpty {}

private struct AnyEncodable: Encodable {
    private let encodeClosure: (Encoder) throws -> Void

    init(_ wrapped: Encodable) {
        self.encodeClosure = { encoder in
            try wrapped.encode(to: encoder)
        }
    }

    func encode(to encoder: Encoder) throws {
        try encodeClosure(encoder)
    }
}
