import SwiftUI

struct LoginScreen: View {
    @ObservedObject var vm: ReelmarkViewModel
    @State private var showPassword = false
    @FocusState private var focusedField: Field?

    private enum Field {
        case serverUrl, username, password
    }

    var body: some View {
        ZStack {
            ReelTheme.background
                .ignoresSafeArea()

            ScrollView {
                VStack {
                    Spacer(minLength: 48)

                    VStack(alignment: .leading, spacing: 16) {
                        HStack(spacing: 12) {
                            Image(systemName: "play.circle.fill")
                                .font(.system(size: 38))
                                .foregroundColor(ReelTheme.accent)

                            VStack(alignment: .leading, spacing: 2) {
                                Text("Reelmark")
                                    .font(.title2.bold())
                                    .foregroundColor(ReelTheme.textPrimary)
                                Text("独立 iOS 审片与快速打分客户端")
                                    .font(.caption)
                                    .foregroundColor(ReelTheme.muted)
                            }
                        }

                        VStack(alignment: .leading, spacing: 6) {
                            Text("服务器地址")
                                .font(.caption)
                                .foregroundColor(ReelTheme.muted)
                            TextField("http://192.168.1.100:58097", text: $vm.serverUrl)
                                .keyboardType(.URL)
                                .textInputAutocapitalization(.never)
                                .autocorrectionDisabled(true)
                                .submitLabel(.next)
                                .focused($focusedField, equals: .serverUrl)
                                .onSubmit { focusedField = .username }
                                .onChange(of: vm.serverUrl) { _ in
                                    vm.loginError = ""
                                    vm.connectionHint = ""
                                }
                                .padding(12)
                                .background(ReelTheme.surfaceVariant)
                                .cornerRadius(10)
                                .foregroundColor(ReelTheme.textPrimary)
                        }

                        VStack(alignment: .leading, spacing: 6) {
                            Text("用户名")
                                .font(.caption)
                                .foregroundColor(ReelTheme.muted)
                            TextField("admin", text: $vm.username)
                                .textInputAutocapitalization(.never)
                                .autocorrectionDisabled(true)
                                .submitLabel(.next)
                                .focused($focusedField, equals: .username)
                                .onSubmit { focusedField = .password }
                                .onChange(of: vm.username) { _ in
                                    vm.loginError = ""
                                }
                                .padding(12)
                                .background(ReelTheme.surfaceVariant)
                                .cornerRadius(10)
                                .foregroundColor(ReelTheme.textPrimary)
                        }

                        VStack(alignment: .leading, spacing: 6) {
                            Text("密码")
                                .font(.caption)
                                .foregroundColor(ReelTheme.muted)
                            HStack(spacing: 8) {
                                Group {
                                    if showPassword {
                                        TextField("请输入密码", text: $vm.password)
                                    } else {
                                        SecureField("请输入密码", text: $vm.password)
                                    }
                                }
                                .textInputAutocapitalization(.never)
                                .autocorrectionDisabled(true)
                                .submitLabel(.done)
                                .focused($focusedField, equals: .password)
                                .onSubmit { vm.login() }
                                .onChange(of: vm.password) { _ in
                                    vm.loginError = ""
                                }
                                .foregroundColor(ReelTheme.textPrimary)

                                Button {
                                    showPassword.toggle()
                                } label: {
                                    Image(systemName: showPassword ? "eye.slash.fill" : "eye.fill")
                                        .foregroundColor(ReelTheme.muted)
                                }
                            }
                            .padding(12)
                            .background(ReelTheme.surfaceVariant)
                            .cornerRadius(10)
                        }

                        if !vm.connectionHint.isEmpty {
                            Text(vm.connectionHint)
                                .font(.caption)
                                .foregroundColor(ReelTheme.watched)
                        }

                        if !vm.loginError.isEmpty {
                            Text(vm.loginError)
                                .font(.caption)
                                .foregroundColor(ReelTheme.danger)
                        }

                        HStack(spacing: 12) {
                            Button {
                                focusedField = nil
                                vm.testConnection()
                            } label: {
                                Text("测试连接")
                                    .font(.subheadline.weight(.medium))
                                    .frame(maxWidth: .infinity)
                                    .padding(.vertical, 12)
                                    .foregroundColor(ReelTheme.textPrimary)
                                    .overlay(
                                        RoundedRectangle(cornerRadius: 12)
                                            .stroke(ReelTheme.muted.opacity(0.45), lineWidth: 1)
                                    )
                            }
                            .disabled(vm.loginLoading)

                            Button {
                                focusedField = nil
                                vm.login()
                            } label: {
                                Group {
                                    if vm.loginLoading {
                                        ProgressView()
                                            .tint(.white)
                                    } else {
                                        Text("登录")
                                            .font(.subheadline.weight(.semibold))
                                    }
                                }
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 12)
                                .background(ReelTheme.accent)
                                .foregroundColor(.white)
                                .cornerRadius(12)
                            }
                            .disabled(vm.loginLoading)
                        }
                        .padding(.top, 4)
                    }
                    .padding(22)
                    .background(ReelTheme.surface)
                    .cornerRadius(20)
                    .padding(.horizontal, 20)

                    Spacer(minLength: 48)
                }
                .frame(minHeight: UIScreen.main.bounds.height * 0.78)
            }
            .scrollDismissesKeyboard(.interactively)
        }
    }
}
