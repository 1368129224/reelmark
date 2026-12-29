import SwiftUI

private func parentAbsDir(_ path: String) -> String {
    var clean = path.trimmingCharacters(in: .whitespacesAndNewlines)
    while clean.count > 1 && clean.hasSuffix("/") {
        clean.removeLast()
    }
    if clean.isEmpty || clean == "/" { return "" }
    guard let idx = clean.lastIndex(of: "/") else { return "" }
    if idx == clean.startIndex { return "/" }
    return String(clean[..<idx])
}

struct DirectoryPickerSheet: View {
    let title: String
    let initialPath: String
    let onBrowse: (String) async -> Result<DirBrowseResponse, Error>
    let onMkdir: (String, String) async -> Result<DirMkdirResponse, Error>
    let onChoose: (String) -> Void
    @Environment(\.dismiss) private var dismiss

    @State private var currentPath: String
    @State private var listing: DirBrowseResponse? = nil
    @State private var loading: Bool = true
    @State private var errorMsg: String = ""
    @State private var newFolderName: String = ""
    @State private var creating: Bool = false

    init(
        title: String,
        initialPath: String,
        onBrowse: @escaping (String) async -> Result<DirBrowseResponse, Error>,
        onMkdir: @escaping (String, String) async -> Result<DirMkdirResponse, Error>,
        onChoose: @escaping (String) -> Void
    ) {
        self.title = title
        self.initialPath = initialPath
        self.onBrowse = onBrowse
        self.onMkdir = onMkdir
        self.onChoose = onChoose
        let trimmed = initialPath.trimmingCharacters(in: .whitespacesAndNewlines)
        _currentPath = State(initialValue: trimmed.isEmpty ? "/media" : trimmed)
    }

    private var parent: String {
        parentAbsDir(currentPath)
    }

    var body: some View {
        NavigationStack {
            VStack(spacing: 10) {
                // Current container & host path
                VStack(alignment: .leading, spacing: 3) {
                    Text(currentPath)
                        .font(.caption.weight(.semibold))
                        .foregroundColor(ReelTheme.textPrimary)
                    if let host = listing?.hostPath, !host.isEmpty {
                        Text("宿主机：\(host)")
                            .font(.caption2)
                            .foregroundColor(ReelTheme.muted)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(10)
                .background(ReelTheme.surfaceVariant)
                .cornerRadius(10)

                // Parent & /media buttons
                HStack(spacing: 8) {
                    Button {
                        if !parent.isEmpty {
                            loadPath(parent)
                        }
                    } label: {
                        Label("上一级", systemImage: "arrow.left")
                            .font(.caption.weight(.medium))
                            .padding(.horizontal, 12)
                            .padding(.vertical, 7)
                            .overlay(
                                RoundedRectangle(cornerRadius: 9)
                                    .stroke(ReelTheme.muted.opacity(0.45), lineWidth: 1)
                            )
                    }
                    .disabled(parent.isEmpty || loading)

                    Button {
                        loadPath("/media")
                    } label: {
                        Text("/media")
                            .font(.caption.weight(.medium))
                            .padding(.horizontal, 12)
                            .padding(.vertical, 7)
                            .overlay(
                                RoundedRectangle(cornerRadius: 9)
                                    .stroke(ReelTheme.muted.opacity(0.45), lineWidth: 1)
                            )
                    }
                    .disabled(currentPath == "/media" || loading)

                    Spacer()
                }

                // Inline create folder
                HStack(spacing: 8) {
                    TextField("新建文件夹名", text: $newFolderName)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled(true)
                        .padding(10)
                        .background(ReelTheme.surfaceVariant)
                        .cornerRadius(9)
                        .foregroundColor(ReelTheme.textPrimary)

                    Button {
                        createFolder()
                    } label: {
                        Group {
                            if creating {
                                ProgressView()
                                    .scaleEffect(0.8)
                                    .tint(.white)
                            } else {
                                Image(systemName: "folder.badge.plus")
                                    .font(.system(size: 16, weight: .semibold))
                            }
                        }
                        .frame(width: 44, height: 40)
                        .background(newFolderName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || creating
                            ? ReelTheme.muted.opacity(0.3)
                            : ReelTheme.accent)
                        .foregroundColor(.white)
                        .cornerRadius(9)
                    }
                    .disabled(newFolderName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || creating)
                }

                if !errorMsg.isEmpty {
                    Text(errorMsg)
                        .font(.caption)
                        .foregroundColor(ReelTheme.danger)
                        .frame(maxWidth: .infinity, alignment: .leading)
                }

                Divider()
                    .background(ReelTheme.surfaceVariant)

                // Subdirectory list
                Group {
                    if loading {
                        Spacer()
                        ProgressView()
                            .tint(ReelTheme.accent)
                        Spacer()
                    } else if listing == nil {
                        Spacer()
                        Text("无法打开此目录，可点上方「上一级」或「/media」重新选择。")
                            .font(.caption)
                            .foregroundColor(ReelTheme.muted)
                            .multilineTextAlignment(.center)
                        Spacer()
                    } else if listing!.dirs.isEmpty {
                        Spacer()
                        Text("当前目录下没有子文件夹，可直接选定当前目录或在上方新建。")
                            .font(.caption)
                            .foregroundColor(ReelTheme.muted)
                            .multilineTextAlignment(.center)
                        Spacer()
                    } else {
                        ScrollView {
                            LazyVStack(spacing: 6) {
                                ForEach(listing!.dirs) { dir in
                                    HStack(spacing: 10) {
                                        Button {
                                            loadPath(dir.absPath)
                                        } label: {
                                            HStack(spacing: 8) {
                                                Image(systemName: "folder.fill")
                                                    .foregroundColor(ReelTheme.star)
                                                Text(dir.name)
                                                    .font(.subheadline)
                                                    .foregroundColor(ReelTheme.textPrimary)
                                                    .lineLimit(1)
                                                Spacer()
                                            }
                                            .contentShape(Rectangle())
                                        }
                                        .buttonStyle(.plain)

                                        Button("选中") {
                                            onChoose(dir.absPath)
                                            dismiss()
                                        }
                                        .font(.caption.weight(.semibold))
                                        .foregroundColor(ReelTheme.accent)
                                        .padding(.horizontal, 8)
                                        .padding(.vertical, 4)
                                    }
                                    .padding(.horizontal, 10)
                                    .padding(.vertical, 9)
                                    .background(ReelTheme.surfaceVariant.opacity(0.65))
                                    .cornerRadius(10)
                                }
                            }
                        }
                    }
                }

                Button {
                    onChoose(currentPath)
                    dismiss()
                } label: {
                    Text("选定当前目录")
                        .font(.subheadline.weight(.semibold))
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 12)
                        .background(loading || currentPath.isEmpty ? ReelTheme.muted.opacity(0.35) : ReelTheme.accent)
                        .foregroundColor(.white)
                        .cornerRadius(12)
                }
                .disabled(loading || currentPath.isEmpty)
            }
            .padding(16)
            .background(ReelTheme.background.ignoresSafeArea())
            .navigationTitle(title)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("取消") { dismiss() }
                }
            }
        }
        .onAppear {
            loadPath(currentPath)
        }
        .preferredColorScheme(.dark)
    }

    private func loadPath(_ target: String) {
        let trimmed = target.trimmingCharacters(in: .whitespacesAndNewlines)
        let clean = trimmed.isEmpty ? "/media" : trimmed
        currentPath = clean
        loading = true
        errorMsg = ""
        Task {
            let result = await onBrowse(clean)
            await MainActor.run {
                switch result {
                case let .success(res):
                    listing = res
                    if !res.absPath.isEmpty {
                        currentPath = res.absPath
                    }
                    loading = false
                case let .failure(err):
                    listing = nil
                    loading = false
                    errorMsg = err.localizedDescription
                }
            }
        }
    }

    private func createFolder() {
        let name = newFolderName.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !name.isEmpty else { return }
        creating = true
        errorMsg = ""
        Task {
            let result = await onMkdir(currentPath, name)
            await MainActor.run {
                creating = false
                switch result {
                case let .success(res):
                    newFolderName = ""
                    let chosen = res.absPath.isEmpty ? "\(currentPath)/\(name)" : res.absPath
                    onChoose(chosen)
                    dismiss()
                case let .failure(err):
                    errorMsg = err.localizedDescription
                }
            }
        }
    }
}
