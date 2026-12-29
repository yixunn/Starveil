import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

enum UserRoute: Hashable {
    case favorites
    case history
    case tasks
    case messages
    case feedback
}

/// 个人中心后台策略配置（控制 `UserScreen.init` 参数个数 <= 5）。
public struct UserFeatureConfig: Sendable, Equatable {
    public let memberEnabled: Bool
    public let shortplay: ShortplayConfig
    public let authPolicy: AuthPolicyConfig

    public init(
        memberEnabled: Bool = true,
        shortplay: ShortplayConfig = .empty,
        authPolicy: AuthPolicyConfig = .default
    ) {
        self.memberEnabled = memberEnabled
        self.shortplay = shortplay
        self.authPolicy = authPolicy
    }
}

/// 个人中心导航动作集合（控制 `UserScreen.init` 参数个数 <= 5）。
@MainActor
public struct UserNavigationActions {
    public let onOpenPay: () -> Void
    public let onSelectVod: (Int) -> Void
    public let onSelectHistory: (UserHistoryItem) -> Void
    public let onSignedOut: () -> Void

    public init(
        onOpenPay: @escaping () -> Void = {},
        onSelectVod: @escaping (Int) -> Void = { _ in },
        onSelectHistory: ((UserHistoryItem) -> Void)? = nil,
        onSignedOut: @escaping () -> Void = {}
    ) {
        self.onOpenPay = onOpenPay
        self.onSelectVod = onSelectVod
        self.onSelectHistory = onSelectHistory ?? { onSelectVod($0.vodId) }
        self.onSignedOut = onSignedOut
    }
}

/// JellyGo `SettingsView` 1:1 复刻：品牌极光背景 + 64pt 渐变头像顶栏 + 26pt 金边 Pro 横幅 + 2×2 玻璃磁贴 + 56pt 缩进分组行。
public struct UserScreen: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.starveilCheckUpdate) private var checkUpdate
    @State private var detail: UserDetail?
    @State private var history: [UserHistoryItem] = []
    @State private var showAuthSheet = false
    @State private var showRenameAlert = false
    @State private var showLogoutConfirm = false
    @State private var nickDraft = ""
    @State private var renameError: String?
    @State private var isCheckingUpdate = false
    @State private var updateNotice: String?
    @State private var diagCase: UserDiagnosticCase = .plain
    @State private var diagLoading = false
    @State private var diagMessage = ""

    private let repository: UserCenterRepository?
    private let sessionRepository: UserSessionRepository?
    private let featureConfig: UserFeatureConfig
    private let actions: UserNavigationActions

    public init(
        repository: UserCenterRepository? = nil,
        sessionRepository: UserSessionRepository? = nil,
        featureConfig: UserFeatureConfig = UserFeatureConfig(),
        actions: UserNavigationActions = UserNavigationActions()
    ) {
        self.repository = repository
        self.sessionRepository = sessionRepository
        self.featureConfig = featureConfig
        self.actions = actions
    }

    public var body: some View {
        VStack(spacing: DesignSpacingToken.none) {
            diagnosticHeader
            diagContent
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            diagnosticPicker
        }
    }
}

private extension UserScreen {
    private var diagnosticHeader: some View {
        VStack(spacing: DesignSpacingToken.xxs) {
            Text("当前: \(diagCase.title)")
                .font(.headline)
            if !diagMessage.isEmpty {
                Text(diagMessage)
                    .font(.caption)
            }
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, DesignSpacingToken.xs)
    }

    private var diagnosticPicker: some View {
        ScrollView {
            LazyVGrid(
                columns: [GridItem(.flexible(), spacing: DesignSpacingToken.xs), GridItem(.flexible())],
                spacing: DesignSpacingToken.xs
            ) {
                ForEach(UserDiagnosticCase.allCases) { item in
                    Button(item.title) {
                        diagMessage = ""
                        diagCase = item
                    }
                    .font(.caption)
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, DesignSpacingToken.xs)
                    .background(
                        item == diagCase ? theme.primary.opacity(0.25) : theme.chipBackground,
                        in: Capsule()
                    )
                }
            }
            .padding(.horizontal, DesignSpacingToken.md)
            .padding(.bottom, DesignSpacingToken.sm)
        }
        .frame(maxHeight: 190)
    }

    @ViewBuilder
    private var diagContent: some View {
        switch diagCase {
        case .plain, .brandPage, .header, .navigation:
            diagnosticModifierProbe
        case .presentation:
            diagnosticPresentationProbe
        case .loading:
            diagnosticLoadingProbe
        case .hero, .banner, .tiles, .rows, .full:
            diagnosticComponentProbe
        }
    }

    @ViewBuilder
    private var diagnosticModifierProbe: some View {
        switch diagCase {
        case .brandPage:
            diagnosticTapProbe.brandPage()
        case .header:
            diagnosticTapProbe.starveilPageHeader("个人中心", revealsTitleOnScroll: true)
        case .navigation:
            diagnosticTapProbe.navigationDestination(for: UserRoute.self) { _ in
                Text("最小占位目标")
            }
        default:
            diagnosticTapProbe
        }
    }

    @ViewBuilder
    private var diagnosticComponentProbe: some View {
        switch diagCase {
        case .hero:
            UserProfileHero(
                detail: nil,
                canLogin: true,
                onTapLogin: { diagMessage = "hero login tap" },
                onTapRename: { diagMessage = "hero rename tap" }
            )
        case .banner:
            UserProBanner(detail: nil, onOpenPay: { diagMessage = "banner tap" })
                .padding(.horizontal, DesignSpacingToken.lg)
        case .tiles:
            UserPrimaryTilesGrid(points: 0, historyCount: 0)
                .padding(.horizontal, DesignSpacingToken.lg)
        case .rows:
            UserGroupedRowsCard(
                viewDuration: "0分钟",
                versionLabel: currentVersionLabel,
                isCheckingUpdate: false,
                agreementURL: nil,
                privacyURL: nil,
                onCheckUpdate: { diagMessage = "rows update tap" }
            )
            .padding(.horizontal, DesignSpacingToken.lg)
        default:
            fullDashboardContent
        }
    }

    private var diagnosticTapProbe: some View {
        VStack(spacing: DesignSpacingToken.sm) {
            Text("诊断项: \(diagCase.title)")
            Button("测试点击") {
                diagMessage = "tap ok: \(diagCase.title)"
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    private var diagnosticPresentationProbe: some View {
        VStack(spacing: DesignSpacingToken.sm) {
            Text("presentation 修饰符")
            Button("打开 sheet") { showAuthSheet = true }
            Button("触发改名 alert") { showRenameAlert = true }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .sheet(isPresented: $showAuthSheet) {
            if let repository {
                UserAuthSheet(repository: repository, authPolicy: featureConfig.authPolicy) { signedIn in
                    detail = signedIn
                }
            } else {
                Text("无 repository")
            }
        }
        .alert("修改昵称", isPresented: $showRenameAlert) {
            TextField("新昵称", text: $nickDraft)
            Button("保存") { Task { await saveNickName() } }
            Button("取消", role: .cancel) {}
        }
        .confirmationDialog("确定退出当前账号？", isPresented: $showLogoutConfirm, titleVisibility: .visible) {
            Button("退出登录", role: .destructive) { Task { await performLogout() } }
            Button("取消", role: .cancel) {}
        }
        .alert("修改昵称失败", isPresented: Binding(
            get: { renameError != nil },
            set: { if !$0 { renameError = nil } }
        )) {
            Button("好", role: .cancel) { renameError = nil }
        } message: {
            Text(renameError ?? "")
        }
    }

    private var diagnosticLoadingProbe: some View {
        VStack(spacing: DesignSpacingToken.sm) {
            Text(diagLoading ? "加载中..." : "加载结束")
            Text("detail: \(detail == nil ? "nil" : "ok")  history: \(history.count)")
            Button("重新加载") { Task { await runDiagnosticLoad() } }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .task { await runDiagnosticLoad() }
    }

    private var fullDashboardContent: some View {
        dashboardScrollContent
            .brandPage()
            .starveilPageHeader("个人中心", revealsTitleOnScroll: true)
            .navigationDestination(for: UserRoute.self) { routeDestination($0) }
            .sheet(isPresented: $showAuthSheet) {
                if let repository {
                    UserAuthSheet(
                        repository: repository,
                        authPolicy: featureConfig.authPolicy
                    ) { signedIn in
                        detail = signedIn
                        Task { await loadHistory() }
                    }
                }
            }
            .alert("修改昵称", isPresented: $showRenameAlert) {
                TextField("新昵称", text: $nickDraft)
                Button("保存") { Task { await saveNickName() } }
                Button("取消", role: .cancel) {}
            }
            .confirmationDialog("确定退出当前账号？", isPresented: $showLogoutConfirm, titleVisibility: .visible) {
                Button("退出登录", role: .destructive) { Task { await performLogout() } }
                Button("取消", role: .cancel) {}
            }
            .alert("修改昵称失败", isPresented: Binding(
                get: { renameError != nil },
                set: { if !$0 { renameError = nil } }
            )) {
                Button("好", role: .cancel) { renameError = nil }
            } message: {
                Text(renameError ?? "")
            }
            .alert("版本更新", isPresented: Binding(
                get: { updateNotice != nil },
                set: { if !$0 { updateNotice = nil } }
            )) {
                Button("好", role: .cancel) { updateNotice = nil }
            } message: {
                Text(updateNotice ?? "")
            }
            .task { await loadInitial() }
            .refreshable { await refreshLiveDetail() }
    }

    private var dashboardScrollContent: some View {
        ScrollView(showsIndicators: false) {
            VStack(alignment: .leading, spacing: DesignSpacingToken.md) {
                UserProfileHero(
                    detail: detail,
                    canLogin: repository != nil,
                    onTapLogin: { showAuthSheet = true },
                    onTapRename: {
                        nickDraft = detail?.nickName ?? ""
                        showRenameAlert = true
                    }
                )
                if featureConfig.memberEnabled {
                    UserProBanner(detail: detail, onOpenPay: actions.onOpenPay)
                }
                UserPrimaryTilesGrid(
                    points: detail?.points ?? 0,
                    historyCount: history.count
                )
                UserGroupedRowsCard(
                    viewDuration: detail?.formattedViewDuration ?? "0分钟",
                    versionLabel: currentVersionLabel,
                    isCheckingUpdate: isCheckingUpdate,
                    agreementURL: featureConfig.authPolicy.safeAgreementURL,
                    privacyURL: featureConfig.authPolicy.safePrivacyURL,
                    onCheckUpdate: { Task { await triggerUpdateCheck() } }
                )
                if detail != nil {
                    UserLogoutButton { showLogoutConfirm = true }
                        .padding(.top, DesignSpacingToken.xs)
                }
            }
            .padding(.horizontal, DesignSpacingToken.lg)
            .padding(.top, DesignSpacingToken.xs)
            .padding(.bottom, DesignSpacingToken.xl)
        }
        .starveilHeaderScrollTracking()
    }

    @ViewBuilder
    private func routeDestination(_ route: UserRoute) -> some View {
        if let repository {
            switch route {
            case .favorites:
                UserFavoritesView(repository: repository, onSelectVod: actions.onSelectVod)
            case .history:
                UserHistoryView(
                    repository: repository,
                    initialItems: history,
                    shortplayConfig: featureConfig.shortplay,
                    onSelectHistory: actions.onSelectHistory
                )
            case .tasks:
                UserTasksSignView(repository: repository)
            case .messages:
                UserMessagesView(repository: repository)
            case .feedback:
                UserFeedbackView(repository: repository)
            }
        }
    }

    func loadInitial() async {
        if let cached = await sessionRepository?.cachedUser() {
            detail = UserDetail(
                userId: cached.userId,
                userName: cached.userName,
                nickName: cached.nickName,
                avatarURL: cached.avatarURL,
                points: cached.points,
                isVIP: cached.isVIP
            )
        }
        await refreshLiveDetail()
    }

    func refreshLiveDetail() async {
        switch await repository?.fetchDetail() {
        case let .success(loaded):
            detail = loaded
            await loadHistory()
        case let .failure(error) where error.isUnauthorized:
            await sessionRepository?.logout()
            detail = nil
            history = []
            actions.onSignedOut()
        default:
            break
        }
    }

    func loadHistory() async {
        if case let .success(list) = await repository?.fetchWatchHistory() {
            history = list
        }
    }

    func saveNickName() async {
        let trimmed = nickDraft.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, let repository else { return }
        switch await repository.updateNickName(trimmed) {
        case .success:
            if case let .success(refreshed) = await repository.fetchDetail() {
                detail = refreshed
            }
        case let .failure(error):
            renameError = error.userMessage
        }
    }

    var currentVersionLabel: String {
        let info = AppVersion.currentBundleVersion()
        return "v\(info.name) (\(info.code))"
    }

    func triggerUpdateCheck() async {
        guard !isCheckingUpdate else { return }
        isCheckingUpdate = true
        let message = await checkUpdate.check()
        isCheckingUpdate = false
        if let message, !message.isEmpty {
            updateNotice = message
        }
    }

    func performLogout() async {
        DeviceCredentialStore.suppressSilentSignIn()
        await repository?.logout()
        await sessionRepository?.logout()
        detail = nil
        history = []
        actions.onSignedOut()
    }

    func runDiagnosticLoad() async {
        diagLoading = true
        await loadInitial()
        diagLoading = false
        diagMessage = "detail=\(detail == nil ? "nil" : "ok") history=\(history.count)"
    }
}
