import SwiftUI

@main
struct ReelmarkApp: App {
    @StateObject private var vm = ReelmarkViewModel()

    var body: some Scene {
        WindowGroup {
            Group {
                switch vm.screen {
                case .login:
                    LoginScreen(vm: vm)
                case .browse:
                    BrowseScreen(vm: vm)
                case .player:
                    PlayerScreen(vm: vm)
                case .settings:
                    SettingsScreen(vm: vm)
                }
            }
            .preferredColorScheme(.dark)
            .tint(ReelTheme.accent)
        }
    }
}
