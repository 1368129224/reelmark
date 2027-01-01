import Foundation

struct SavedSession: Equatable {
    static let defaultServerUrl = "http://192.168.1.100:58097"

    var serverUrl: String = SavedSession.defaultServerUrl
    var username: String = "admin"
    var token: String = ""
    var expiresAt: Int64 = 0
    var lastSourceId: String = ""
    var autoAdvanceOnRate: Bool = false
    var transcodeEnabled: Bool = false
    var streamQuality: String = "orig"
    var lastTranscodeProfile: String = "720p"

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
        static let transcodeEnabled = "reelmark.transcode_enabled"
        static let streamQuality = "reelmark.stream_quality"
        static let lastTranscodeProfile = "reelmark.last_transcode_profile"
    }

    init(defaults: UserDefaults = .standard) {
        self.defaults = defaults
    }

    func load() -> SavedSession {
        let enabled = defaults.bool(forKey: Keys.transcodeEnabled)
        let rawQuality = defaults.string(forKey: Keys.streamQuality) ?? "orig"
        let rawLast = defaults.string(forKey: Keys.lastTranscodeProfile) ?? "720p"
        let safeLast = (rawLast == "1080p" || rawLast == "720p" || rawLast == "540p") ? rawLast : "720p"
        let safeQuality: String
        if !enabled {
            safeQuality = "orig"
        } else if rawQuality == "1080p" || rawQuality == "720p" || rawQuality == "540p" {
            safeQuality = rawQuality
        } else {
            safeQuality = safeLast
        }
        return SavedSession(
            serverUrl: defaults.string(forKey: Keys.serverUrl) ?? SavedSession.defaultServerUrl,
            username: defaults.string(forKey: Keys.username) ?? "admin",
            token: defaults.string(forKey: Keys.token) ?? "",
            expiresAt: Int64(defaults.object(forKey: Keys.expiresAt) as? Int64 ?? Int64(defaults.integer(forKey: Keys.expiresAt))),
            lastSourceId: defaults.string(forKey: Keys.lastSourceId) ?? "",
            autoAdvanceOnRate: defaults.bool(forKey: Keys.autoAdvanceOnRate),
            transcodeEnabled: enabled,
            streamQuality: safeQuality,
            lastTranscodeProfile: safeLast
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

    func saveTranscodePreference(enabled: Bool, quality: String, lastProfile: String) {
        defaults.set(enabled, forKey: Keys.transcodeEnabled)
        defaults.set(quality, forKey: Keys.streamQuality)
        defaults.set(lastProfile, forKey: Keys.lastTranscodeProfile)
    }

    func clearToken() {
        defaults.removeObject(forKey: Keys.token)
        defaults.removeObject(forKey: Keys.expiresAt)
    }
}
