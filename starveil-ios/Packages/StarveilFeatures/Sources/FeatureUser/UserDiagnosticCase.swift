/// 诊断页逐项开关：一次出包即可定位是哪一项让 iOS 16 卡死。
enum UserDiagnosticCase: String, CaseIterable, Identifiable {
    case plain
    case brandPage
    case header
    case navigation
    case presentation
    case loading
    case hero
    case banner
    case tiles
    case rows
    case full

    var id: String { rawValue }

    var title: String {
        switch self {
        case .plain: return "1 基线"
        case .brandPage: return "a brandPage"
        case .header: return "b starveilPageHeader"
        case .navigation: return "c navigationDestination"
        case .presentation: return "d sheet/alert"
        default: return componentTitle
        }
    }

    private var componentTitle: String {
        switch self {
        case .loading: return "e loadInitial 数据"
        case .hero: return "f UserProfileHero"
        case .banner: return "g UserProBanner"
        case .tiles: return "h UserPrimaryTilesGrid"
        case .rows: return "i UserGroupedRowsCard"
        default: return "j 全部一起"
        }
    }
}
