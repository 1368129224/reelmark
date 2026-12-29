import SwiftUI

enum ReelTheme {
    static let background = Color(hex: 0x0B0F1A)
    static let surface = Color(hex: 0x141B2D)
    static let surfaceVariant = Color(hex: 0x1E293B)
    static let accent = Color(hex: 0x3B82F6)
    static let star = Color(hex: 0xFBBF24)
    static let watched = Color(hex: 0x22C55E)
    static let danger = Color(hex: 0xEF4444)
    static let muted = Color(hex: 0x94A3B8)
    static let textPrimary = Color(hex: 0xF1F5F9)
}

extension Color {
    init(hex: UInt32, alpha: Double = 1.0) {
        let r = Double((hex >> 16) & 0xFF) / 255.0
        let g = Double((hex >> 8) & 0xFF) / 255.0
        let b = Double(hex & 0xFF) / 255.0
        self.init(.sRGB, red: r, green: g, blue: b, opacity: alpha)
    }
}
