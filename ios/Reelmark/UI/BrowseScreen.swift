import SwiftUI

private let filterOptions: [(key: String, label: String)] = [
    ("", "全部"),
    ("unwatched", "未看"),
    ("watching", "在看"),
    ("watched", "已看"),
    ("unrated", "未评"),
    ("rated", "已评"),
    ("organized", "已整理"),
]

private let sortOptions: [(field: String, order: String, label: String)] = [
    ("name", "asc", "名称 ↑"),
    ("name", "desc", "名称 ↓"),
    ("mtime", "desc", "最新 ↓"),
    ("rating", "desc", "评分 ↓"),
    ("size", "desc", "大小 ↓"),
    ("duration", "desc", "时长 ↓"),
]

struct BrowseScreen: View {
    @ObservedObject var vm: ReelmarkViewModel
    @State private var organizeSheetOpen = false
    @State private var batchRateSheetOpen = false
    @State private var searchExpanded = false
    @State private var logoutConfirmOpen = false

    private var selectedSource: SourceStat? {
        vm.sources.first(where: { $0.id == vm.selectedSourceId })
    }

    private var hasSelection: Bool {
        !vm.selectedIds.isEmpty
    }

    var body: some View {
        ZStack(alignment: .bottom) {
            ReelTheme.background
                .ignoresSafeArea()

            VStack(spacing: 0) {
                topBar
                headerControls

                if !vm.browseError.isEmpty {
                    Text(vm.browseError)
                        .font(.footnote)
                        .foregroundColor(ReelTheme.danger)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(.horizontal, 14)
                        .padding(.vertical, 10)
                }

                contentList
            }

            if let toast = vm.toastMessage {
                Text(toast)
                    .font(.subheadline)
                    .foregroundColor(.white)
                    .padding(.horizontal, 16)
                    .padding(.vertical, 9)
                    .background(Color.black.opacity(0.86))
                    .clipShape(Capsule())
                    .padding(.bottom, 20)
                    .transition(.opacity)
                    .zIndex(20)
            }
        }
        .sheet(isPresented: $batchRateSheetOpen) {
            BatchRateSheet(count: vm.selectedIds.count) { stars in
                batchRateSheetOpen = false
                vm.batchRateSelected(stars)
            }
        }
        .sheet(isPresented: $organizeSheetOpen) {
            BatchOrganizeSheet(count: vm.selectedIds.count, targets: vm.targets) { targetId in
                organizeSheetOpen = false
                vm.batchOrganizeSelected(targetId: targetId)
            }
        }
        .alert("确认退出登录", isPresented: $logoutConfirmOpen) {
            Button("取消", role: .cancel) {}
            Button("退出登录", role: .destructive) {
                vm.logout()
            }
        } message: {
            Text("退出后需要重新输入密码连接服务器，确定退出吗？")
        }
    }

    // MARK: - Top Bar

    private var topBar: some View {
        HStack(spacing: 8) {
            Button {
                vm.openSettings()
            } label: {
                Image(systemName: "gearshape.fill")
                    .font(.system(size: 18))
                    .foregroundColor(ReelTheme.textPrimary)
                    .frame(width: 36, height: 36)
            }

            Menu {
                ForEach(vm.sources) { src in
                    Button {
                        vm.selectSource(src.id)
                    } label: {
                        HStack {
                            Text("\(src.name) (\(src.total))")
                            if src.id == vm.selectedSourceId {
                                Image(systemName: "checkmark")
                            }
                        }
                    }
                }
            } label: {
                HStack(spacing: 6) {
                    Image(systemName: "folder.fill")
                        .font(.caption)
                        .foregroundColor(ReelTheme.star)
                    Text(selectedSource.map { "\($0.name) (\($0.total))" } ?? "Reelmark")
                        .font(.subheadline.weight(.semibold))
                        .foregroundColor(ReelTheme.textPrimary)
                        .lineLimit(1)
                    Image(systemName: "chevron.down")
                        .font(.caption2.bold())
                        .foregroundColor(ReelTheme.muted)
                }
                .padding(.horizontal, 10)
                .padding(.vertical, 6)
                .background(ReelTheme.surfaceVariant)
                .clipShape(Capsule())
            }

            Spacer()

            Button {
                withAnimation(.easeInOut(duration: 0.2)) {
                    searchExpanded.toggle()
                    if !searchExpanded && !vm.searchQuery.isEmpty {
                        vm.searchQuery = ""
                        vm.submitSearch()
                    }
                }
            } label: {
                Image(systemName: searchExpanded ? "xmark.circle.fill" : "magnifyingglass")
                    .font(.system(size: 17))
                    .foregroundColor(searchExpanded ? ReelTheme.accent : ReelTheme.textPrimary)
                    .frame(width: 34, height: 34)
            }

            Menu {
                ForEach(sortOptions, id: \.label) { opt in
                    Button {
                        vm.setSort(field: opt.field, order: opt.order)
                    } label: {
                        HStack {
                            Text(opt.label)
                            if vm.sortField == opt.field && vm.sortOrder == opt.order {
                                Image(systemName: "checkmark")
                            }
                        }
                    }
                }
            } label: {
                Image(systemName: "arrow.up.arrow.down")
                    .font(.system(size: 16))
                    .foregroundColor(ReelTheme.textPrimary)
                    .frame(width: 34, height: 34)
            }

            Button {
                vm.refreshBrowse()
            } label: {
                Image(systemName: "arrow.clockwise")
                    .font(.system(size: 17))
                    .foregroundColor(ReelTheme.textPrimary)
                    .frame(width: 34, height: 34)
            }

            Button {
                logoutConfirmOpen = true
            } label: {
                Image(systemName: "rectangle.portrait.and.arrow.right")
                    .font(.system(size: 17))
                    .foregroundColor(ReelTheme.textPrimary)
                    .frame(width: 34, height: 34)
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .background(ReelTheme.surface)
    }

    // MARK: - Header Controls

    private var headerControls: some View {
        VStack(alignment: .leading, spacing: 8) {
            if searchExpanded {
                HStack(spacing: 8) {
                    Image(systemName: "magnifyingglass")
                        .foregroundColor(ReelTheme.muted)
                    TextField("搜索文件名或标题…", text: $vm.searchQuery)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled(true)
                        .submitLabel(.search)
                        .onSubmit { vm.submitSearch() }
                        .foregroundColor(ReelTheme.textPrimary)
                    if !vm.searchQuery.isEmpty {
                        Button {
                            vm.searchQuery = ""
                            vm.submitSearch()
                        } label: {
                            Image(systemName: "xmark.circle.fill")
                                .foregroundColor(ReelTheme.muted)
                        }
                    }
                    Button("搜索") {
                        vm.submitSearch()
                    }
                    .font(.caption.weight(.semibold))
                    .padding(.horizontal, 10)
                    .padding(.vertical, 6)
                    .background(ReelTheme.accent)
                    .foregroundColor(.white)
                    .cornerRadius(8)
                }
                .padding(.horizontal, 10)
                .padding(.vertical, 7)
                .background(ReelTheme.surfaceVariant)
                .cornerRadius(10)
            }

            if vm.sources.count > 1 {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 8) {
                        ForEach(vm.sources) { src in
                            let active = src.id == vm.selectedSourceId
                            Button {
                                vm.selectSource(src.id)
                            } label: {
                                HStack(spacing: 5) {
                                    Image(systemName: "folder.fill")
                                        .font(.caption)
                                        .foregroundColor(active ? .white : ReelTheme.star)
                                    Text("\(src.name) (\(src.total))")
                                        .font(.caption.weight(active ? .semibold : .regular))
                                        .foregroundColor(active ? .white : ReelTheme.textPrimary)
                                }
                                .padding(.horizontal, 12)
                                .padding(.vertical, 6)
                                .background(active ? ReelTheme.accent : ReelTheme.surfaceVariant)
                                .clipShape(Capsule())
                            }
                        }
                    }
                }
            }

            // Filter chips
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 8) {
                    ForEach(filterOptions, id: \.key) { opt in
                        let selected = vm.filter == opt.key
                        Button {
                            vm.setFilter(opt.key)
                        } label: {
                            Text(opt.label)
                                .font(.caption.weight(selected ? .semibold : .medium))
                                .padding(.horizontal, 12)
                                .padding(.vertical, 6)
                                .background(selected ? ReelTheme.accent.opacity(0.24) : ReelTheme.surfaceVariant)
                                .foregroundColor(selected ? ReelTheme.accent : ReelTheme.textPrimary)
                                .overlay(
                                    Capsule()
                                        .stroke(selected ? ReelTheme.accent : Color.clear, lineWidth: 1)
                                )
                                .clipShape(Capsule())
                        }
                    }
                }
            }

            // Breadcrumb + Swipe Player button
            HStack(spacing: 8) {
                if !vm.currentDir.isEmpty {
                    Button {
                        vm.navigateUpDirectory()
                    } label: {
                        Image(systemName: "chevron.left")
                            .font(.caption.bold())
                            .foregroundColor(ReelTheme.accent)
                            .padding(6)
                            .background(ReelTheme.surfaceVariant)
                            .clipShape(Circle())
                    }
                }

                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 4) {
                        Button {
                            vm.navigateToBreadcrumb(index: -1)
                        } label: {
                            Text(selectedSource?.name ?? "源根目录")
                                .font(.subheadline.weight(.medium))
                                .foregroundColor(ReelTheme.accent)
                        }
                        ForEach(Array(vm.breadcrumb.enumerated()), id: \.offset) { idx, crumb in
                            Text("/")
                                .font(.caption)
                                .foregroundColor(ReelTheme.muted)
                            Button {
                                vm.navigateToBreadcrumb(index: idx)
                            } label: {
                                Text(lastPathSegment(crumb))
                                    .font(.subheadline.weight(.medium))
                                    .foregroundColor(ReelTheme.accent)
                            }
                        }
                    }
                }

                if !vm.items.isEmpty {
                    Button {
                        vm.openPlayer(index: 0)
                    } label: {
                        HStack(spacing: 4) {
                            Image(systemName: "play.fill")
                                .font(.caption)
                            Text("刷片 (\(vm.items.count))")
                                .font(.caption.weight(.semibold))
                        }
                        .padding(.horizontal, 12)
                        .padding(.vertical, 7)
                        .background(ReelTheme.accent)
                        .foregroundColor(.white)
                        .clipShape(Capsule())
                    }
                }
            }

            if !vm.items.isEmpty {
                let watchedCount = vm.items.filter { $0.watched }.count
                let ratedCount = vm.items.filter { $0.rating > 0 }.count
                Text("本页 \(vm.items.count) 个视频 · 已看 \(watchedCount) · 已评 \(ratedCount)")
                    .font(.caption2)
                    .foregroundColor(ReelTheme.muted)
            }

            if hasSelection {
                batchActionBar
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .background(ReelTheme.surface)
    }

    // MARK: - Batch Action Bar

    private var batchActionBar: some View {
        let allSelected = !vm.items.isEmpty && vm.selectedIds.count == vm.items.count
        return VStack(spacing: 8) {
            HStack {
                Text("已选 \(vm.selectedIds.count) 项")
                    .font(.subheadline.weight(.semibold))
                    .foregroundColor(ReelTheme.textPrimary)
                Spacer()
                Button(allSelected ? "取消全选" : "全选本页") {
                    vm.selectAllVisible()
                }
                .font(.caption.weight(.medium))
                .foregroundColor(ReelTheme.accent)
                .disabled(vm.batchBusy)

                Button("清空") {
                    vm.clearSelection()
                }
                .font(.caption.weight(.medium))
                .foregroundColor(ReelTheme.muted)
                .padding(.leading, 10)
                .disabled(vm.batchBusy)
            }

            HStack(spacing: 6) {
                batchOutlineButton("已看") { vm.batchMarkWatched(true) }
                batchOutlineButton("未看") { vm.batchMarkWatched(false) }
                batchOutlineButton("打分") { batchRateSheetOpen = true }

                Button {
                    organizeSheetOpen = true
                } label: {
                    HStack(spacing: 4) {
                        if vm.batchBusy {
                            ProgressView()
                                .scaleEffect(0.75)
                                .tint(.white)
                        } else {
                            Image(systemName: "folder.badge.gearshape")
                                .font(.caption)
                            Text("整理")
                                .font(.caption.weight(.semibold))
                        }
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 8)
                    .background(vm.targets.isEmpty ? ReelTheme.muted.opacity(0.35) : ReelTheme.accent)
                    .foregroundColor(.white)
                    .cornerRadius(9)
                }
                .disabled(vm.batchBusy || vm.targets.isEmpty)
            }
        }
        .padding(10)
        .background(ReelTheme.surfaceVariant)
        .cornerRadius(12)
    }

    private func batchOutlineButton(_ title: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Text(title)
                .font(.caption.weight(.medium))
                .lineLimit(1)
                .frame(maxWidth: .infinity)
                .padding(.vertical, 8)
                .foregroundColor(ReelTheme.textPrimary)
                .overlay(
                    RoundedRectangle(cornerRadius: 9)
                        .stroke(ReelTheme.muted.opacity(0.45), lineWidth: 1)
                )
        }
        .disabled(vm.batchBusy)
    }

    // MARK: - Content List

    @ViewBuilder
    private var contentList: some View {
        if vm.browseLoading {
            Spacer()
            ProgressView()
                .tint(ReelTheme.accent)
            Spacer()
        } else if vm.dirs.isEmpty && vm.items.isEmpty {
            Spacer()
            Text("当前目录没有可播放的视频")
                .font(.subheadline)
                .foregroundColor(ReelTheme.muted)
            Spacer()
        } else {
            ScrollViewReader { proxy in
                ScrollView {
                    LazyVStack(spacing: 8) {
                        Color.clear
                            .frame(height: 0)
                            .id("list-top")

                        ForEach(vm.dirs, id: \.self) { dirPath in
                            Button {
                                vm.enterDirectory(dirPath)
                            } label: {
                                HStack(spacing: 12) {
                                    Image(systemName: "folder.fill")
                                        .font(.title3)
                                        .foregroundColor(ReelTheme.star)
                                    Text(lastPathSegment(dirPath))
                                        .font(.body.weight(.medium))
                                        .foregroundColor(ReelTheme.textPrimary)
                                        .lineLimit(1)
                                    Spacer()
                                    Image(systemName: "chevron.right")
                                        .font(.caption)
                                        .foregroundColor(ReelTheme.muted)
                                }
                                .padding(.horizontal, 14)
                                .padding(.vertical, 12)
                                .background(ReelTheme.surface)
                                .cornerRadius(12)
                            }
                            .buttonStyle(.plain)
                        }

                        ForEach(Array(vm.items.enumerated()), id: \.element.id) { idx, item in
                            MediaItemRowView(
                                item: item,
                                checked: vm.selectedIds.contains(item.id),
                                selectionMode: hasSelection,
                                onToggleCheck: { vm.toggleSelect(item.id) },
                                onPlay: { vm.openPlayer(index: idx) }
                            )
                        }

                        if vm.items.count < vm.totalItems {
                            Button {
                                vm.loadMoreBrowse()
                            } label: {
                                HStack(spacing: 8) {
                                    if vm.loadingMore {
                                        ProgressView()
                                            .scaleEffect(0.8)
                                    }
                                    Text(vm.loadingMore ? "加载中…" : "加载更多（已显示 \(vm.items.count) / \(vm.totalItems)）")
                                        .font(.subheadline.weight(.medium))
                                }
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 12)
                                .background(ReelTheme.surface)
                                .foregroundColor(ReelTheme.accent)
                                .cornerRadius(12)
                            }
                            .disabled(vm.loadingMore)
                        }
                    }
                    .padding(12)
                }
                .refreshable {
                    vm.refreshBrowse()
                }
                .onChange(of: vm.selectedSourceId) { _ in
                    proxy.scrollTo("list-top", anchor: .top)
                }
                .onChange(of: vm.currentDir) { _ in
                    proxy.scrollTo("list-top", anchor: .top)
                }
                .onChange(of: vm.filter) { _ in
                    proxy.scrollTo("list-top", anchor: .top)
                }
            }
        }
    }
}

// MARK: - Media Item Row

private struct MediaItemRowView: View {
    let item: MediaItem
    let checked: Bool
    let selectionMode: Bool
    let onToggleCheck: () -> Void
    let onPlay: () -> Void

    var body: some View {
        HStack(spacing: 10) {
            Button(action: onToggleCheck) {
                Image(systemName: checked ? "checkmark.square.fill" : "square")
                    .font(.system(size: 21))
                    .foregroundColor(checked ? ReelTheme.accent : ReelTheme.muted)
                    .frame(width: 28, height: 28)
            }
            .buttonStyle(.plain)

            VStack(alignment: .leading, spacing: 4) {
                Text(item.displayTitle)
                    .font(.body.weight(.medium))
                    .foregroundColor(ReelTheme.textPrimary)
                    .lineLimit(1)

                HStack(spacing: 8) {
                    Text(formatFileSize(item.size))
                        .font(.caption2)
                        .foregroundColor(ReelTheme.muted)

                    if item.duration > 0 {
                        Text(formatDurationSec(item.duration))
                            .font(.caption2)
                            .foregroundColor(ReelTheme.muted)
                    }

                    if !item.orgTag.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                        Text(item.orgTag)
                            .font(.caption2)
                            .foregroundColor(ReelTheme.textPrimary)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 2)
                            .background(ReelTheme.surfaceVariant)
                            .cornerRadius(6)
                    }

                    if item.watched {
                        Image(systemName: "checkmark.circle.fill")
                            .font(.caption)
                            .foregroundColor(ReelTheme.watched)
                    }
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)

            if item.rating > 0 {
                HStack(spacing: 2) {
                    Image(systemName: "star.fill")
                        .font(.caption2)
                        .foregroundColor(ReelTheme.star)
                    Text("\(item.rating)")
                        .font(.caption.bold())
                        .foregroundColor(ReelTheme.star)
                }
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(ReelTheme.star.opacity(0.16))
                .clipShape(Capsule())
            }

            if selectionMode {
                Button(action: onPlay) {
                    Image(systemName: "play.fill")
                        .font(.subheadline)
                        .foregroundColor(ReelTheme.accent)
                        .frame(width: 30, height: 30)
                }
                .buttonStyle(.plain)
            }
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 10)
        .background(checked ? ReelTheme.accent.opacity(0.22) : ReelTheme.surface)
        .cornerRadius(12)
        .contentShape(Rectangle())
        .onTapGesture {
            if selectionMode {
                onToggleCheck()
            } else {
                onPlay()
            }
        }
    }
}

// MARK: - Batch Rate Sheet

private struct BatchRateSheet: View {
    let count: Int
    let onPickStars: (Int) -> Void
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            VStack(spacing: 20) {
                Text("选择星级后会同步将所选视频标为已看：")
                    .font(.subheadline)
                    .foregroundColor(ReelTheme.muted)
                    .frame(maxWidth: .infinity, alignment: .leading)

                HStack(spacing: 0) {
                    ForEach(1 ... 5, id: \.self) { star in
                        Button {
                            onPickStars(star)
                        } label: {
                            VStack(spacing: 4) {
                                Image(systemName: "star.fill")
                                    .font(.system(size: 30))
                                    .foregroundColor(ReelTheme.star)
                                Text("\(star)")
                                    .font(.subheadline.bold())
                                    .foregroundColor(ReelTheme.star)
                            }
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 10)
                            .background(ReelTheme.surfaceVariant)
                            .cornerRadius(12)
                        }
                        .padding(.horizontal, 4)
                    }
                }

                Button(role: .destructive) {
                    onPickStars(0)
                } label: {
                    Text("清除评分")
                        .font(.subheadline.weight(.medium))
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 12)
                        .background(ReelTheme.surfaceVariant)
                        .cornerRadius(12)
                }

                Spacer()
            }
            .padding(18)
            .background(ReelTheme.background.ignoresSafeArea())
            .navigationTitle("批量打分（\(count) 个视频）")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("取消") { dismiss() }
                }
            }
        }
        .presentationDetents([.height(280)])
        .preferredColorScheme(.dark)
    }
}

// MARK: - Batch Organize Sheet

private struct BatchOrganizeSheet: View {
    let count: Int
    let targets: [TargetInfo]
    let onConfirm: (String) -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var chosenTargetId: String = ""

    var body: some View {
        NavigationStack {
            VStack(alignment: .leading, spacing: 14) {
                Text("将把已选的 \(count) 个文件整理到以下目标目录（按各文件保存的星级/分类/名称重命名）：")
                    .font(.subheadline)
                    .foregroundColor(ReelTheme.muted)

                ScrollView {
                    VStack(spacing: 8) {
                        ForEach(targets) { target in
                            let selected = chosenTargetId == target.id
                            Button {
                                chosenTargetId = target.id
                            } label: {
                                HStack(spacing: 12) {
                                    Image(systemName: selected ? "largecircle.fill.circle" : "circle")
                                        .foregroundColor(selected ? ReelTheme.accent : ReelTheme.muted)
                                        .font(.title3)

                                    VStack(alignment: .leading, spacing: 2) {
                                        Text("\(target.name) (\(target.mode == "copy" ? "复制" : "移动"))")
                                            .font(.subheadline.weight(.medium))
                                            .foregroundColor(ReelTheme.textPrimary)
                                        Text(target.path)
                                            .font(.caption2)
                                            .foregroundColor(ReelTheme.muted)
                                            .lineLimit(1)
                                    }
                                    Spacer()
                                }
                                .padding(12)
                                .background(selected ? ReelTheme.accent.opacity(0.18) : ReelTheme.surface)
                                .cornerRadius(12)
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }

                Button {
                    onConfirm(chosenTargetId)
                } label: {
                    Text("开始整理")
                        .font(.subheadline.weight(.semibold))
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 12)
                        .background(chosenTargetId.isEmpty ? ReelTheme.muted.opacity(0.35) : ReelTheme.accent)
                        .foregroundColor(.white)
                        .cornerRadius(12)
                }
                .disabled(chosenTargetId.isEmpty)
            }
            .padding(18)
            .background(ReelTheme.background.ignoresSafeArea())
            .navigationTitle("确认批量整理")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("取消") { dismiss() }
                }
            }
        }
        .onAppear {
            if chosenTargetId.isEmpty {
                chosenTargetId = targets.first?.id ?? ""
            }
        }
        .presentationDetents([.medium, .large])
        .preferredColorScheme(.dark)
    }
}
