import Foundation

// MARK: - Auth & Info

struct ServerInfo: Codable, Equatable {
    var name: String = ""
    var version: String = ""
    var apiVersion: String = ""
    var auth: [String] = []

    enum CodingKeys: String, CodingKey {
        case name, version
        case apiVersion = "api_version"
        case auth
    }

    init(name: String = "", version: String = "", apiVersion: String = "", auth: [String] = []) {
        self.name = name
        self.version = version
        self.apiVersion = apiVersion
        self.auth = auth
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        version = try c.decodeIfPresent(String.self, forKey: .version) ?? ""
        apiVersion = try c.decodeIfPresent(String.self, forKey: .apiVersion) ?? ""
        auth = try c.decodeIfPresent([String].self, forKey: .auth) ?? []
    }
}

struct LoginRequest: Codable {
    var username: String
    var password: String
    var ttlDays: Int = 30

    enum CodingKeys: String, CodingKey {
        case username, password
        case ttlDays = "ttl_days"
    }
}

struct RefreshRequest: Codable {
    var ttlDays: Int = 30

    enum CodingKeys: String, CodingKey {
        case ttlDays = "ttl_days"
    }
}

struct TokenResponse: Codable, Equatable {
    var ok: Bool = false
    var username: String = ""
    var token: String = ""
    var tokenType: String = "Bearer"
    var expiresAt: Int64 = 0

    enum CodingKeys: String, CodingKey {
        case ok, username, token
        case tokenType = "token_type"
        case expiresAt = "expires_at"
    }

    init(ok: Bool = false, username: String = "", token: String = "", tokenType: String = "Bearer", expiresAt: Int64 = 0) {
        self.ok = ok
        self.username = username
        self.token = token
        self.tokenType = tokenType
        self.expiresAt = expiresAt
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        ok = try c.decodeIfPresent(Bool.self, forKey: .ok) ?? false
        username = try c.decodeIfPresent(String.self, forKey: .username) ?? ""
        token = try c.decodeIfPresent(String.self, forKey: .token) ?? ""
        tokenType = try c.decodeIfPresent(String.self, forKey: .tokenType) ?? "Bearer"
        expiresAt = try c.decodeIfPresent(Int64.self, forKey: .expiresAt) ?? 0
    }
}

struct Capabilities: Codable, Equatable {
    var transcode: Bool = false
    var confirmDelete: Bool = true
    var confirmOrganize: Bool = true
    var defaultTarget: String = ""
    var sse: Bool = true

    enum CodingKeys: String, CodingKey {
        case transcode
        case confirmDelete = "confirm_delete"
        case confirmOrganize = "confirm_organize"
        case defaultTarget = "default_target"
        case sse
    }

    init(transcode: Bool = false, confirmDelete: Bool = true, confirmOrganize: Bool = true, defaultTarget: String = "", sse: Bool = true) {
        self.transcode = transcode
        self.confirmDelete = confirmDelete
        self.confirmOrganize = confirmOrganize
        self.defaultTarget = defaultTarget
        self.sse = sse
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        transcode = try c.decodeIfPresent(Bool.self, forKey: .transcode) ?? false
        confirmDelete = try c.decodeIfPresent(Bool.self, forKey: .confirmDelete) ?? true
        confirmOrganize = try c.decodeIfPresent(Bool.self, forKey: .confirmOrganize) ?? true
        defaultTarget = try c.decodeIfPresent(String.self, forKey: .defaultTarget) ?? ""
        sse = try c.decodeIfPresent(Bool.self, forKey: .sse) ?? true
    }
}

struct MeResponse: Codable, Equatable {
    var username: String = ""
    var version: String = ""
    var apiVersion: String = ""
    var authMethod: String = ""
    var uiTheme: String = "auto"
    var capabilities: Capabilities = Capabilities()

    enum CodingKeys: String, CodingKey {
        case username, version
        case apiVersion = "api_version"
        case authMethod = "auth_method"
        case uiTheme = "ui_theme"
        case capabilities
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        username = try c.decodeIfPresent(String.self, forKey: .username) ?? ""
        version = try c.decodeIfPresent(String.self, forKey: .version) ?? ""
        apiVersion = try c.decodeIfPresent(String.self, forKey: .apiVersion) ?? ""
        authMethod = try c.decodeIfPresent(String.self, forKey: .authMethod) ?? ""
        uiTheme = try c.decodeIfPresent(String.self, forKey: .uiTheme) ?? "auto"
        capabilities = try c.decodeIfPresent(Capabilities.self, forKey: .capabilities) ?? Capabilities()
    }
}

// MARK: - Sources & Browse

struct SourceStat: Codable, Equatable, Identifiable {
    var id: String = ""
    var name: String = ""
    var path: String = ""
    var enabled: Bool = true
    var total: Int = 0
    var watched: Int = 0
    var rated: Int = 0
    var watchedUnrated: Int = 0
    var missing: Int = 0

    enum CodingKeys: String, CodingKey {
        case id, name, path, enabled, total, watched, rated
        case watchedUnrated = "watched_unrated"
        case missing
    }

    init(
        id: String = "",
        name: String = "",
        path: String = "",
        enabled: Bool = true,
        total: Int = 0,
        watched: Int = 0,
        rated: Int = 0,
        watchedUnrated: Int = 0,
        missing: Int = 0
    ) {
        self.id = id
        self.name = name
        self.path = path
        self.enabled = enabled
        self.total = total
        self.watched = watched
        self.rated = rated
        self.watchedUnrated = watchedUnrated
        self.missing = missing
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decodeIfPresent(String.self, forKey: .id) ?? ""
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        path = try c.decodeIfPresent(String.self, forKey: .path) ?? ""
        enabled = try c.decodeIfPresent(Bool.self, forKey: .enabled) ?? true
        total = try c.decodeIfPresent(Int.self, forKey: .total) ?? 0
        watched = try c.decodeIfPresent(Int.self, forKey: .watched) ?? 0
        rated = try c.decodeIfPresent(Int.self, forKey: .rated) ?? 0
        watchedUnrated = try c.decodeIfPresent(Int.self, forKey: .watchedUnrated) ?? 0
        missing = try c.decodeIfPresent(Int.self, forKey: .missing) ?? 0
    }
}

struct MediaItem: Codable, Equatable, Identifiable {
    var id: Int64 = 0
    var sourceId: String = ""
    var relPath: String = ""
    var name: String = ""
    var title: String = ""
    var size: Int64 = 0
    var mtime: Int64 = 0
    var ext: String = ""
    var kind: String = "video"
    var duration: Double = 0.0
    var width: Int = 0
    var height: Int = 0
    var rating: Int = 0
    var watched: Bool = false
    var watchedAt: Int64 = 0
    var ratedAt: Int64 = 0
    var orgTag: String = ""
    var orgStars: Int = 0
    var position: Double = 0.0
    var status: String = "present"
    var organized: Bool = false
    var organizedTo: String = ""

    enum CodingKeys: String, CodingKey {
        case id
        case sourceId = "source_id"
        case relPath = "rel_path"
        case name, title, size, mtime, ext, kind, duration, width, height, rating, watched
        case watchedAt = "watched_at"
        case ratedAt = "rated_at"
        case orgTag = "org_tag"
        case orgStars = "org_stars"
        case position, status, organized
        case organizedTo = "organized_to"
    }

    init(
        id: Int64 = 0,
        sourceId: String = "",
        relPath: String = "",
        name: String = "",
        title: String = "",
        size: Int64 = 0,
        mtime: Int64 = 0,
        ext: String = "",
        kind: String = "video",
        duration: Double = 0.0,
        width: Int = 0,
        height: Int = 0,
        rating: Int = 0,
        watched: Bool = false,
        watchedAt: Int64 = 0,
        ratedAt: Int64 = 0,
        orgTag: String = "",
        orgStars: Int = 0,
        position: Double = 0.0,
        status: String = "present",
        organized: Bool = false,
        organizedTo: String = ""
    ) {
        self.id = id
        self.sourceId = sourceId
        self.relPath = relPath
        self.name = name
        self.title = title
        self.size = size
        self.mtime = mtime
        self.ext = ext
        self.kind = kind
        self.duration = duration
        self.width = width
        self.height = height
        self.rating = rating
        self.watched = watched
        self.watchedAt = watchedAt
        self.ratedAt = ratedAt
        self.orgTag = orgTag
        self.orgStars = orgStars
        self.position = position
        self.status = status
        self.organized = organized
        self.organizedTo = organizedTo
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decodeIfPresent(Int64.self, forKey: .id) ?? 0
        sourceId = try c.decodeIfPresent(String.self, forKey: .sourceId) ?? ""
        relPath = try c.decodeIfPresent(String.self, forKey: .relPath) ?? ""
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        title = try c.decodeIfPresent(String.self, forKey: .title) ?? ""
        size = try c.decodeIfPresent(Int64.self, forKey: .size) ?? 0
        mtime = try c.decodeIfPresent(Int64.self, forKey: .mtime) ?? 0
        ext = try c.decodeIfPresent(String.self, forKey: .ext) ?? ""
        kind = try c.decodeIfPresent(String.self, forKey: .kind) ?? "video"
        duration = try c.decodeIfPresent(Double.self, forKey: .duration) ?? 0.0
        width = try c.decodeIfPresent(Int.self, forKey: .width) ?? 0
        height = try c.decodeIfPresent(Int.self, forKey: .height) ?? 0
        rating = try c.decodeIfPresent(Int.self, forKey: .rating) ?? 0
        watched = try c.decodeIfPresent(Bool.self, forKey: .watched) ?? false
        watchedAt = try c.decodeIfPresent(Int64.self, forKey: .watchedAt) ?? 0
        ratedAt = try c.decodeIfPresent(Int64.self, forKey: .ratedAt) ?? 0
        orgTag = try c.decodeIfPresent(String.self, forKey: .orgTag) ?? ""
        orgStars = try c.decodeIfPresent(Int.self, forKey: .orgStars) ?? 0
        position = try c.decodeIfPresent(Double.self, forKey: .position) ?? 0.0
        status = try c.decodeIfPresent(String.self, forKey: .status) ?? "present"
        organized = try c.decodeIfPresent(Bool.self, forKey: .organized) ?? false
        organizedTo = try c.decodeIfPresent(String.self, forKey: .organizedTo) ?? ""
    }

    var displayTitle: String {
        let trimmed = title.trimmingCharacters(in: .whitespacesAndNewlines)
        if !trimmed.isEmpty && trimmed != "未命名" {
            return title
        }
        return deriveDefaultTitle(name)
    }

    var effectiveTag: String {
        let trimmed = orgTag.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? deriveDefaultTag(relPath) : orgTag
    }

    var organizedFileName: String {
        let starLabel = rating > 0 ? "\(rating)星" : "0星"
        let suffix = ext.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? "" : ext
        return "\(starLabel)-\(effectiveTag)-\(displayTitle)\(suffix)"
    }

    var resolutionText: String {
        (width > 0 && height > 0) ? "\(width)×\(height)" : ""
    }
}

struct BrowseResponse: Codable, Equatable {
    var dir: String = ""
    var breadcrumb: [String] = []
    var dirs: [String] = []
    var items: [MediaItem] = []
    var page: Int = 1
    var pageSize: Int = 200
    var total: Int = 0

    enum CodingKeys: String, CodingKey {
        case dir, breadcrumb, dirs, items, page
        case pageSize = "page_size"
        case total
    }

    init(dir: String = "", breadcrumb: [String] = [], dirs: [String] = [], items: [MediaItem] = [], page: Int = 1, pageSize: Int = 200, total: Int = 0) {
        self.dir = dir
        self.breadcrumb = breadcrumb
        self.dirs = dirs
        self.items = items
        self.page = page
        self.pageSize = pageSize
        self.total = total
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        dir = try c.decodeIfPresent(String.self, forKey: .dir) ?? ""
        breadcrumb = try c.decodeIfPresent([String].self, forKey: .breadcrumb) ?? []
        dirs = try c.decodeIfPresent([String].self, forKey: .dirs) ?? []
        items = try c.decodeIfPresent([MediaItem].self, forKey: .items) ?? []
        page = try c.decodeIfPresent(Int.self, forKey: .page) ?? 1
        pageSize = try c.decodeIfPresent(Int.self, forKey: .pageSize) ?? 200
        total = try c.decodeIfPresent(Int.self, forKey: .total) ?? 0
    }
}

// MARK: - Media Actions

struct RatingRequest: Codable {
    var stars: Int
}

struct RatingResponse: Codable {
    var ok: Bool = false
    var stars: Int = 0

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        ok = try c.decodeIfPresent(Bool.self, forKey: .ok) ?? false
        stars = try c.decodeIfPresent(Int.self, forKey: .stars) ?? 0
    }
}

struct OrgMetaRequest: Codable {
    var tag: String
    var name: String
    var stars: Int? = nil
    var suffix: Bool = false
}

struct OrgMetaResponse: Codable {
    var ok: Bool = false
    var orgTag: String = ""
    var orgStars: Int = 0
    var title: String = ""

    enum CodingKeys: String, CodingKey {
        case ok
        case orgTag = "org_tag"
        case orgStars = "org_stars"
        case title
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        ok = try c.decodeIfPresent(Bool.self, forKey: .ok) ?? false
        orgTag = try c.decodeIfPresent(String.self, forKey: .orgTag) ?? ""
        orgStars = try c.decodeIfPresent(Int.self, forKey: .orgStars) ?? 0
        title = try c.decodeIfPresent(String.self, forKey: .title) ?? ""
    }
}

struct WatchedRequest: Codable {
    var watched: Bool
}

struct WatchedResponse: Codable {
    var ok: Bool = false
    var watched: Bool = false

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        ok = try c.decodeIfPresent(Bool.self, forKey: .ok) ?? false
        watched = try c.decodeIfPresent(Bool.self, forKey: .watched) ?? false
    }
}

struct ProgressRequest: Codable {
    var position: Double
    var duration: Double
    var width: Int = 0
    var height: Int = 0
    var ended: Bool = false
    var playing: Bool = false
}

struct ProgressResponse: Codable {
    var ok: Bool = false
    var watched: Bool = false
    var position: Double = 0.0

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        ok = try c.decodeIfPresent(Bool.self, forKey: .ok) ?? false
        watched = try c.decodeIfPresent(Bool.self, forKey: .watched) ?? false
        position = try c.decodeIfPresent(Double.self, forKey: .position) ?? 0.0
    }
}

struct DurationRequest: Codable {
    var duration: Double
    var width: Int
    var height: Int
}

struct SimpleOkResponse: Codable {
    var ok: Bool = false

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        ok = try c.decodeIfPresent(Bool.self, forKey: .ok) ?? false
    }
}

struct BatchMediaRequest: Codable {
    var ids: [Int64]
    var action: String
    var watched: Bool? = nil
    var stars: Int? = nil
}

struct BatchMediaResponse: Codable {
    var ok: Bool = false
    var updated: Int = 0

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        ok = try c.decodeIfPresent(Bool.self, forKey: .ok) ?? false
        updated = try c.decodeIfPresent(Int.self, forKey: .updated) ?? 0
    }
}

// MARK: - Organize

struct TargetInfo: Codable, Equatable, Identifiable {
    var id: String = ""
    var name: String = ""
    var path: String = ""
    var root: String = ""
    var mode: String = "move"
    var onConflict: String = "rename"
    var template: String = ""
    var subdirTemplate: String = ""
    var exists: Bool = true

    enum CodingKeys: String, CodingKey {
        case id, name, path, root, mode
        case onConflict = "on_conflict"
        case template
        case subdirTemplate = "subdir_template"
        case exists
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decodeIfPresent(String.self, forKey: .id) ?? ""
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        path = try c.decodeIfPresent(String.self, forKey: .path) ?? ""
        root = try c.decodeIfPresent(String.self, forKey: .root) ?? ""
        mode = try c.decodeIfPresent(String.self, forKey: .mode) ?? "move"
        onConflict = try c.decodeIfPresent(String.self, forKey: .onConflict) ?? "rename"
        template = try c.decodeIfPresent(String.self, forKey: .template) ?? ""
        subdirTemplate = try c.decodeIfPresent(String.self, forKey: .subdirTemplate) ?? ""
        exists = try c.decodeIfPresent(Bool.self, forKey: .exists) ?? true
    }
}

struct OrganizeRunRequest: Codable {
    var targetId: String
    var ids: [Int64]
    var confirm: Bool = true

    enum CodingKeys: String, CodingKey {
        case targetId = "target_id"
        case ids, confirm
    }
}

struct OrganizeRunResponse: Codable {
    var batchId: Int64 = 0

    enum CodingKeys: String, CodingKey {
        case batchId = "batch_id"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        batchId = try c.decodeIfPresent(Int64.self, forKey: .batchId) ?? 0
    }
}

struct OrganizeBatch: Codable, Equatable {
    var id: Int64 = 0
    var targetId: String = ""
    var mode: String = "move"
    var okCount: Int = 0
    var failCount: Int = 0
    var status: String = ""

    enum CodingKeys: String, CodingKey {
        case id
        case targetId = "target_id"
        case mode
        case okCount = "ok_count"
        case failCount = "fail_count"
        case status
    }

    init(id: Int64 = 0, targetId: String = "", mode: String = "move", okCount: Int = 0, failCount: Int = 0, status: String = "") {
        self.id = id
        self.targetId = targetId
        self.mode = mode
        self.okCount = okCount
        self.failCount = failCount
        self.status = status
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decodeIfPresent(Int64.self, forKey: .id) ?? 0
        targetId = try c.decodeIfPresent(String.self, forKey: .targetId) ?? ""
        mode = try c.decodeIfPresent(String.self, forKey: .mode) ?? "move"
        okCount = try c.decodeIfPresent(Int.self, forKey: .okCount) ?? 0
        failCount = try c.decodeIfPresent(Int.self, forKey: .failCount) ?? 0
        status = try c.decodeIfPresent(String.self, forKey: .status) ?? ""
    }
}

struct BatchDetailResponse: Codable {
    var batch: OrganizeBatch = OrganizeBatch()

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        batch = try c.decodeIfPresent(OrganizeBatch.self, forKey: .batch) ?? OrganizeBatch()
    }
}

// MARK: - Settings & Dirs

struct SourceConfigDto: Codable, Equatable, Identifiable {
    var id: String = ""
    var name: String = ""
    var path: String = ""
    var enabled: Bool = true
    var exclude: [String] = ["@eaDir", ".*"]

    init(id: String = "", name: String = "", path: String = "", enabled: Bool = true, exclude: [String] = ["@eaDir", ".*"]) {
        self.id = id
        self.name = name
        self.path = path
        self.enabled = enabled
        self.exclude = exclude
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decodeIfPresent(String.self, forKey: .id) ?? ""
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        path = try c.decodeIfPresent(String.self, forKey: .path) ?? ""
        enabled = try c.decodeIfPresent(Bool.self, forKey: .enabled) ?? true
        exclude = try c.decodeIfPresent([String].self, forKey: .exclude) ?? ["@eaDir", ".*"]
    }
}

struct TargetConfigDto: Codable, Equatable, Identifiable {
    var id: String = ""
    var name: String = ""
    var path: String = ""
    var mode: String = "move"
    var onConflict: String = "rename"
    var template: String = ""
    var subdirTemplate: String = ""

    enum CodingKeys: String, CodingKey {
        case id, name, path, mode
        case onConflict = "on_conflict"
        case template
        case subdirTemplate = "subdir_template"
    }

    init(
        id: String = "",
        name: String = "",
        path: String = "",
        mode: String = "move",
        onConflict: String = "rename",
        template: String = "",
        subdirTemplate: String = ""
    ) {
        self.id = id
        self.name = name
        self.path = path
        self.mode = mode
        self.onConflict = onConflict
        self.template = template
        self.subdirTemplate = subdirTemplate
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decodeIfPresent(String.self, forKey: .id) ?? ""
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        path = try c.decodeIfPresent(String.self, forKey: .path) ?? ""
        mode = try c.decodeIfPresent(String.self, forKey: .mode) ?? "move"
        onConflict = try c.decodeIfPresent(String.self, forKey: .onConflict) ?? "rename"
        template = try c.decodeIfPresent(String.self, forKey: .template) ?? ""
        subdirTemplate = try c.decodeIfPresent(String.self, forKey: .subdirTemplate) ?? ""
    }
}

struct OrganizeConfigDto: Codable, Equatable {
    var defaultTarget: String = ""
    var requireWatched: Bool = true
    var minStars: Int = 1
    var keepOrganizedInList: Bool = true
    var confirmOrganize: Bool = true

    enum CodingKeys: String, CodingKey {
        case defaultTarget = "default_target"
        case requireWatched = "require_watched"
        case minStars = "min_stars"
        case keepOrganizedInList = "keep_organized_in_list"
        case confirmOrganize = "confirm_organize"
    }

    init(
        defaultTarget: String = "",
        requireWatched: Bool = true,
        minStars: Int = 1,
        keepOrganizedInList: Bool = true,
        confirmOrganize: Bool = true
    ) {
        self.defaultTarget = defaultTarget
        self.requireWatched = requireWatched
        self.minStars = minStars
        self.keepOrganizedInList = keepOrganizedInList
        self.confirmOrganize = confirmOrganize
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        defaultTarget = try c.decodeIfPresent(String.self, forKey: .defaultTarget) ?? ""
        requireWatched = try c.decodeIfPresent(Bool.self, forKey: .requireWatched) ?? true
        minStars = try c.decodeIfPresent(Int.self, forKey: .minStars) ?? 1
        keepOrganizedInList = try c.decodeIfPresent(Bool.self, forKey: .keepOrganizedInList) ?? true
        confirmOrganize = try c.decodeIfPresent(Bool.self, forKey: .confirmOrganize) ?? true
    }
}

struct PlaybackConfigDto: Codable, Equatable {
    var watchedThreshold: Double = 0.9
    var saveProgress: Bool = true
    var resetProgressOnUnwatch: Bool = true

    enum CodingKeys: String, CodingKey {
        case watchedThreshold = "watched_threshold"
        case saveProgress = "save_progress"
        case resetProgressOnUnwatch = "reset_progress_on_unwatch"
    }

    init(watchedThreshold: Double = 0.9, saveProgress: Bool = true, resetProgressOnUnwatch: Bool = true) {
        self.watchedThreshold = watchedThreshold
        self.saveProgress = saveProgress
        self.resetProgressOnUnwatch = resetProgressOnUnwatch
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        watchedThreshold = try c.decodeIfPresent(Double.self, forKey: .watchedThreshold) ?? 0.9
        saveProgress = try c.decodeIfPresent(Bool.self, forKey: .saveProgress) ?? true
        resetProgressOnUnwatch = try c.decodeIfPresent(Bool.self, forKey: .resetProgressOnUnwatch) ?? true
    }
}

struct ServerConfigBundle: Codable, Equatable {
    var sources: [SourceConfigDto] = []
    var targets: [TargetConfigDto] = []
    var organize: OrganizeConfigDto = OrganizeConfigDto()
    var playback: PlaybackConfigDto = PlaybackConfigDto()

    init(
        sources: [SourceConfigDto] = [],
        targets: [TargetConfigDto] = [],
        organize: OrganizeConfigDto = OrganizeConfigDto(),
        playback: PlaybackConfigDto = PlaybackConfigDto()
    ) {
        self.sources = sources
        self.targets = targets
        self.organize = organize
        self.playback = playback
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        sources = try c.decodeIfPresent([SourceConfigDto].self, forKey: .sources) ?? []
        targets = try c.decodeIfPresent([TargetConfigDto].self, forKey: .targets) ?? []
        organize = try c.decodeIfPresent(OrganizeConfigDto.self, forKey: .organize) ?? OrganizeConfigDto()
        playback = try c.decodeIfPresent(PlaybackConfigDto.self, forKey: .playback) ?? PlaybackConfigDto()
    }
}

struct HostPathInfo: Codable, Equatable {
    var container: String = ""
    var host: String = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        container = try c.decodeIfPresent(String.self, forKey: .container) ?? ""
        host = try c.decodeIfPresent(String.self, forKey: .host) ?? ""
    }
}

struct SettingsResponse: Codable, Equatable {
    var config: ServerConfigBundle = ServerConfigBundle()
    var hostPaths: [String: HostPathInfo] = [:]

    enum CodingKeys: String, CodingKey {
        case config
        case hostPaths = "host_paths"
    }

    init(config: ServerConfigBundle = ServerConfigBundle(), hostPaths: [String: HostPathInfo] = [:]) {
        self.config = config
        self.hostPaths = hostPaths
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        config = try c.decodeIfPresent(ServerConfigBundle.self, forKey: .config) ?? ServerConfigBundle()
        hostPaths = try c.decodeIfPresent([String: HostPathInfo].self, forKey: .hostPaths) ?? [:]
    }
}

struct SettingsUpdateRequest: Codable {
    var sources: [SourceConfigDto]? = nil
    var targets: [TargetConfigDto]? = nil
    var organize: OrganizeConfigDto? = nil
    var playback: PlaybackConfigDto? = nil
}

struct SettingsUpdateResponse: Codable {
    var ok: Bool = false
    var reloaded: Bool = false
    var scanTriggered: Bool = false

    enum CodingKeys: String, CodingKey {
        case ok, reloaded
        case scanTriggered = "scan_triggered"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        ok = try c.decodeIfPresent(Bool.self, forKey: .ok) ?? false
        reloaded = try c.decodeIfPresent(Bool.self, forKey: .reloaded) ?? false
        scanTriggered = try c.decodeIfPresent(Bool.self, forKey: .scanTriggered) ?? false
    }
}

struct DirBrowseRequest: Codable {
    var root: String
    var sub: String = ""
}

struct DirEntry: Codable, Equatable, Identifiable {
    var name: String = ""
    var path: String = ""
    var absPath: String = ""
    var hostPath: String = ""

    var id: String { absPath.isEmpty ? "\(path)/\(name)" : absPath }

    enum CodingKeys: String, CodingKey {
        case name, path
        case absPath = "abs_path"
        case hostPath = "host_path"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        path = try c.decodeIfPresent(String.self, forKey: .path) ?? ""
        absPath = try c.decodeIfPresent(String.self, forKey: .absPath) ?? ""
        hostPath = try c.decodeIfPresent(String.self, forKey: .hostPath) ?? ""
    }
}

struct DirBrowseResponse: Codable, Equatable {
    var root: String = ""
    var path: String = ""
    var absPath: String = ""
    var parent: String = ""
    var hostPath: String = ""
    var dirs: [DirEntry] = []

    enum CodingKeys: String, CodingKey {
        case root, path
        case absPath = "abs_path"
        case parent
        case hostPath = "host_path"
        case dirs
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        root = try c.decodeIfPresent(String.self, forKey: .root) ?? ""
        path = try c.decodeIfPresent(String.self, forKey: .path) ?? ""
        absPath = try c.decodeIfPresent(String.self, forKey: .absPath) ?? ""
        parent = try c.decodeIfPresent(String.self, forKey: .parent) ?? ""
        hostPath = try c.decodeIfPresent(String.self, forKey: .hostPath) ?? ""
        dirs = try c.decodeIfPresent([DirEntry].self, forKey: .dirs) ?? []
    }
}

struct DirMkdirRequest: Codable {
    var root: String
    var sub: String = ""
    var name: String
}

struct DirMkdirResponse: Codable, Equatable {
    var ok: Bool = false
    var path: String = ""
    var absPath: String = ""
    var hostPath: String = ""

    enum CodingKeys: String, CodingKey {
        case ok, path
        case absPath = "abs_path"
        case hostPath = "host_path"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        ok = try c.decodeIfPresent(Bool.self, forKey: .ok) ?? false
        path = try c.decodeIfPresent(String.self, forKey: .path) ?? ""
        absPath = try c.decodeIfPresent(String.self, forKey: .absPath) ?? ""
        hostPath = try c.decodeIfPresent(String.self, forKey: .hostPath) ?? ""
    }
}

struct TestPathsRequest: Codable {
    var sources: [SourceConfigDto]
    var targets: [TargetConfigDto]
}

struct PathTestResult: Codable, Equatable {
    var id: String = ""
    var kind: String = ""
    var path: String = ""
    var ok: Bool = false
    var message: String = ""

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decodeIfPresent(String.self, forKey: .id) ?? ""
        kind = try c.decodeIfPresent(String.self, forKey: .kind) ?? ""
        path = try c.decodeIfPresent(String.self, forKey: .path) ?? ""
        ok = try c.decodeIfPresent(Bool.self, forKey: .ok) ?? false
        message = try c.decodeIfPresent(String.self, forKey: .message) ?? ""
    }
}

struct TestPathsResponse: Codable {
    var results: [PathTestResult] = []

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        results = try c.decodeIfPresent([PathTestResult].self, forKey: .results) ?? []
    }
}

struct ScanRequest: Codable {
    var source: String = ""
}

struct ScanResponse: Codable {
    var scanId: Int64 = 0

    enum CodingKeys: String, CodingKey {
        case scanId = "scan_id"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        scanId = try c.decodeIfPresent(Int64.self, forKey: .scanId) ?? 0
    }
}

struct ApiErrorBody: Codable {
    var error: String?
    var errors: [String]?
}

// MARK: - Helpers

private let telegramPrefixRegex = try? NSRegularExpression(pattern: #"^-?\d+_\d+_(?:\d+_?)?"#)
private let trailingIndexRegex = try? NSRegularExpression(pattern: #"\s*\(\d+\)$"#)

func deriveDefaultTag(_ relPath: String) -> String {
    let parts = relPath.split(separator: "/").map(String.init).filter { !$0.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }
    return parts.count > 1 ? parts[parts.count - 2] : "未分类"
}

func deriveDefaultTitle(_ fileName: String) -> String {
    let stem: String
    if let dot = fileName.lastIndex(of: "."), dot > fileName.startIndex {
        stem = String(fileName[..<dot]).trimmingCharacters(in: .whitespacesAndNewlines)
    } else {
        stem = fileName.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    let stripped: String
    if let regex = telegramPrefixRegex {
        let range = NSRange(stem.startIndex..., in: stem)
        stripped = regex.stringByReplacingMatches(in: stem, options: [], range: range, withTemplate: "")
            .trimmingCharacters(in: .whitespacesAndNewlines)
    } else {
        stripped = stem
    }

    let shortName: String
    if let regex = trailingIndexRegex {
        let range = NSRange(stripped.startIndex..., in: stripped)
        shortName = regex.stringByReplacingMatches(in: stripped, options: [], range: range, withTemplate: "")
            .trimmingCharacters(in: .whitespacesAndNewlines)
    } else {
        shortName = stripped
    }

    if !shortName.isEmpty { return shortName }
    if !stripped.isEmpty { return stripped }
    if !stem.isEmpty { return stem }
    return "未命名"
}

func normalizeServerUrl(_ raw: String) -> String {
    var trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
    while trimmed.hasSuffix("/") {
        trimmed.removeLast()
    }
    if trimmed.isEmpty { return "" }
    let lower = trimmed.lowercased()
    if lower.hasPrefix("http://") || lower.hasPrefix("https://") {
        return trimmed
    }
    return "http://\(trimmed)"
}

func formatFileSize(_ bytes: Int64) -> String {
    if bytes <= 0 { return "0 B" }
    let units = ["B", "KB", "MB", "GB", "TB"]
    var v = Double(bytes)
    var idx = 0
    while v >= 1024.0 && idx < units.count - 1 {
        v /= 1024.0
        idx += 1
    }
    if idx == 0 {
        return "\(bytes) B"
    }
    return String(format: "%.1f %@", v, units[idx])
}

func formatDurationSec(_ sec: Double) -> String {
    let total = max(0, Int64(sec))
    let h = total / 3600
    let m = (total % 3600) / 60
    let s = total % 60
    if h > 0 {
        return String(format: "%d:%02d:%02d", h, m, s)
    }
    return String(format: "%02d:%02d", m, s)
}

func lastPathSegment(_ path: String) -> String {
    let trimmed = path.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
    if trimmed.isEmpty { return "" }
    return trimmed.split(separator: "/").last.map(String.init) ?? trimmed
}

func parentRelativePath(_ path: String) -> String {
    let trimmed = path.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
    guard let slash = trimmed.lastIndex(of: "/") else { return "" }
    return String(trimmed[..<slash])
}
