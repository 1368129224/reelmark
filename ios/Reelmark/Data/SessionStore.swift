import Foundation

struct SavedSession: Equatable {
    static let defaultServerUrl = "http://192.168.1.100:58097"

    var serverUrl: String = SavedSession.defaultServerUrl
    var username: String = "admin"
    var token: String = ""
    var expiresAt: Int64 = 0
    var lastSourceId: String = ""
    var autoAdvanceOnRate: Bool = false

    var isLoggedIn: Bool {
        !serverUrl.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            !token.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }
}

/// Uses UserDefaults instead of Keychain entitlements so unsigned builds run reliably inside LiveContainer.
final class SessionStore {
    private let defaults: UserDefaults

    private enum Keys {
        static let serverUrl = "reelmark.server_url"
        static let username = "reelmark.username"
        static let token = "reelmark.token"
        static let expiresAt = "reelmark.expires_at"
        static let lastSourceId = "reelmark.last_source_id"
        static let autoAdvanceOnRate = "reelmark.auto_advance_on_rate"
    }

    init(defaults: UserDefaults = .standard) {
        self.defaults = defaults
    }

    func load() -> SavedSession {
        SavedSession(
            serverUrl: defaults.string(forKey: Keys.serverUrl) ?? SavedSession.defaultServerUrl,
            username: defaults.string(forKey: Keys.username) ?? "admin",
            token: defaults.string(forKey: Keys.token) ?? "",
            expiresAt: Int64(defaults.object(forKey: Keys.expiresAt) as? Int64 ?? Int64(defaults.integer(forKey: Keys.expiresAt))),
            lastSourceId: defaults.string(forKey: Keys.lastSourceId) ?? "",
            autoAdvanceOnRate: defaults.bool(forKey: Keys.autoAdvanceOnRate)
        )
    }

    func saveLogin(serverUrl: String, username: String, token: String, expiresAt: Int64) {
        defaults.set(serverUrl, forKey: Keys.serverUrl)
        defaults.set(username, forKey: Keys.username)
        defaults.set(token, forKey: Keys.token)
        defaults.set(expiresAt, forKey: Keys.expiresAt)
    }

    func saveLastSource(_ sourceId: String) {
        defaults.set(sourceId, forKey: Keys.lastSourceId)
    }

    func saveAutoAdvanceOnRate(_ enabled: Bool) {
        defaults.set(enabled, forKey: Keys.autoAdvanceOnRate)
    }

    func clearToken() {
        defaults.removeObject(forKey: Keys.token)
        defaults.removeObject(forKey: Keys.expiresAt)
    }
}
