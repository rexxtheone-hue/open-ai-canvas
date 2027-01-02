import { lazy, Suspense, type ReactNode } from "react";
import { createBrowserRouter, Navigate, Outlet, useLocation } from "react-router";

import { RequireAuth } from "@/components/auth/require-auth";
import { FullScreenLoader, WorkspaceRouteLoader } from "@/components/ui/aceternity/full-screen-loader";
import { loadAssetsPage, loadCanvasPage, loadCanvasProjectPage, loadCreatePage, loadInspirationsPage, loadProjectDetailPage, loadProjectsPage } from "@/lib/workspace-route-modules";
import { CanvasRefreshShell } from "@/pages/canvas/canvas-refresh-shell";
import { AuthScene } from "@/pages/auth/auth-scene";
import RouteErrorPage from "@/pages/route-error";
import { isGuestWorkspacePath } from "@/lib/guest-workspace";
import { useUserStore } from "@/stores/use-user-store";

const AdminPage = lazy(() => import("@/pages/admin"));
const AnalyticsPage = lazy(() => import("@/pages/admin/admin-route-pages").then((module) => ({ default: module.AnalyticsPage })));
const AnnouncementsPage = lazy(() => import("@/pages/admin/admin-route-pages").then((module) => ({ default: module.AnnouncementsPage })));
const BannerAnnouncementsPage = lazy(() => import("@/pages/admin/admin-route-pages").then((module) => ({ default: module.BannerAnnouncementsPage })));
const StorageResourcesPage = lazy(() => import("@/pages/admin/admin-route-pages").then((module) => ({ default: module.StorageResourcesPage })));
const CreditOperationsPage = lazy(() => import("@/pages/admin/admin-route-pages").then((module) => ({ default: module.CreditOperationsPage })));
const AccessSettingsPage = lazy(() => import("@/pages/admin/admin-route-pages").then((module) => ({ default: module.AccessSettingsPage })));
const EmailSettingsPage = lazy(() => import("@/pages/admin/admin-route-pages").then((module) => ({ default: module.EmailSettingsPage })));
const FeatureAvailabilityPage = lazy(() => import("@/pages/admin/admin-route-pages").then((module) => ({ default: module.FeatureAvailabilityPage })));
const AgentLessonsPage = lazy(() => import("@/pages/admin/admin-route-pages").then((module) => ({ default: module.AgentLessonsPage })));
const ChannelsPage = lazy(() => import("@/pages/admin/channels/channels-page"));
const LogicalModelsPage = lazy(() => import("@/pages/admin/logical-models/logical-models-page"));
const AdminPluginsPage = lazy(() => import("@/pages/admin/plugins/plugins-page"));
const SkillCurationPage = lazy(() => import("@/pages/admin/skill-curation-page"));
const AdminPaymentsPage = lazy(() => import("@/pages/admin/payments/payments-page"));
const LogsPage = lazy(() => import("@/pages/admin/logs/logs-page"));
const LoginLogsPage = lazy(() => import("@/pages/admin/login-logs/login-logs-page"));
const RedemptionCodesPage = lazy(() => import("@/pages/admin/redemption-codes/redemption-codes-page"));
const RuntimePolicySettingsPage = lazy(() => import("@/pages/admin/settings/runtime-policy-settings-page"));
const AppearanceSettingsPage = lazy(() => import("@/pages/admin/settings/appearance-settings-page"));
const DrawingEngineSettingsPage = lazy(() => import("@/pages/admin/settings/drawing-engine-settings-page"));
const BillingCurrencySettingsPage = lazy(() => import("@/pages/admin/settings/billing-currency-settings-page"));
const StorageSettingsPage = lazy(() => import("@/pages/admin/settings/storage-settings-page"));
const ArkPrivateAssetsSettingsPage = lazy(() => import("@/pages/admin/settings/ark-private-assets-settings-page"));
const ResponseInterceptionSettingsPage = lazy(() => import("@/pages/admin/settings/response-interception-settings-page"));
const ThirdPartySettingsPage = lazy(() => import("@/pages/admin/settings/libtv-settings-page"));
const WorkbenchToolsPage = lazy(() => import("@/pages/admin/workbench-tools/workbench-tools-page"));
const SystemUpdatePage = lazy(() => import("@/pages/admin/settings/system-update-page"));
const SystemPerformancePage = lazy(() => import("@/pages/admin/settings/system-performance-page"));
const StoryboardPromptsPage = lazy(() => import("@/pages/admin/storyboard-prompts/storyboard-prompts-page"));
const UsersPage = lazy(() => import("@/pages/admin/users/users-page"));
const AgenciesPage = lazy(() => import("@/pages/admin/agencies/agencies-page"));
const AgencyDetailPage = lazy(() => import("@/pages/admin/agencies/agency-detail-page"));
const AgencyClientsPage = lazy(() => import("@/pages/admin/agency-clients/agency-clients-page"));
const AgencyClientDetailPage = lazy(() => import("@/pages/admin/agency-clients/agency-client-detail-page"));
const AgencyDiscountsPage = lazy(() => import("@/pages/admin/agencies/agency-discounts-page"));
const AgencyPricesPage = lazy(() => import("@/pages/admin/agencies/agency-prices-page"));
const AgencyPoolPage = lazy(() => import("@/pages/admin/agencies/agency-own-pages").then((module) => ({ default: module.AgencyPoolPage })));
const AgencyDomainsPage = lazy(() => import("@/pages/admin/agencies/agency-own-pages").then((module) => ({ default: module.AgencyDomainsPage })));
const AgencyStaffPage = lazy(() => import("@/pages/admin/agencies/agency-own-pages").then((module) => ({ default: module.AgencyStaffPage })));
const AssetsPage = lazy(loadAssetsPage);
const LoginPage = lazy(() => import("@/pages/auth/login"));
const RegisterPage = lazy(() => import("@/pages/auth/register"));
const ForgotPasswordPage = lazy(() => import("@/pages/auth/forgot-password"));
const CanvasPage = lazy(loadCanvasPage);
const CanvasProjectPage = lazy(loadCanvasProjectPage);
const SharedCanvasPage = lazy(() => import("@/pages/canvas/shared"));
const CreatePage = lazy(loadCreatePage);
const StudioEntryPage = lazy(() => import("@/pages/studio/studio-entry"));
const LandingPage = lazy(() => import("@/pages/landing"));
const StudioHomePage = lazy(() => import("@/pages/studio/studio-home"));
const StudioToolPage = lazy(() => import("@/pages/studio/studio-tool-page"));
const StudioToolsPage = lazy(() => import("@/pages/studio/studio-pages").then((module) => ({ default: module.StudioToolsPage })));
const StudioMediaPage = lazy(() => import("@/pages/studio/studio-pages").then((module) => ({ default: module.StudioMediaPage })));
const StudioSpecialtyToolRoute = lazy(() => import("@/pages/studio/studio-pages").then((module) => ({ default: module.StudioSpecialtyToolRoute })));
const StudioToolsBrowser = lazy(() => import("@/pages/studio/studio-workspace").then((module) => ({ default: module.StudioToolsBrowser })));
const StudioDirectorPage = lazy(() => import("@/pages/studio/studio-director-page"));
const StudioDirectorWorkspace = lazy(() => import("@/pages/studio/studio-director-workspace"));
const ShortDramaHomePage = lazy(() => import("@/pages/studio/short-drama/short-drama-home"));
const ShortDramaProjectPage = lazy(() => import("@/pages/studio/short-drama/short-drama-project"));
const AgentStudioPage = lazy(() => import("@/pages/studio/agent-studio/agent-studio"));
const StudioCharactersPage = lazy(() => import("@/pages/studio/studio-characters-page"));
const StudioBrandPage = lazy(() => import("@/pages/studio/studio-brand"));
const StudioInspirePage = lazy(() => import("@/pages/studio/studio-inspire"));
const StudioTemplatesPage = lazy(() => import("@/pages/studio/studio-templates"));
const StudioCreatorsPage = lazy(() => import("@/pages/studio/studio-creators"));
const StudioProfilePage = lazy(() => import("@/pages/studio/studio-profile").then((module) => ({ default: module.StudioProfilePage })));
const StudioMyProfileRedirect = lazy(() => import("@/pages/studio/studio-profile").then((module) => ({ default: module.StudioMyProfileRedirect })));
const StudioPublicProfilePage = lazy(() => import("@/pages/studio/studio-profile").then((module) => ({ default: module.StudioPublicProfilePage })));
const StudioPricingPage = lazy(() => import("@/pages/studio/studio-pricing"));
const StudioMcpPage = lazy(() => import("@/pages/studio/studio-mcp"));
const StudioPartnerPage = lazy(() => import("@/pages/studio/studio-partner"));
const StudioCoursePage = lazy(() => import("@/pages/studio/studio-course"));
const StudioCanvasPage = lazy(() => import("@/pages/studio/studio-canvas"));
const StudioSettingsPage = lazy(() => import("@/pages/studio/studio-settings"));
const StudioCanvasLibraryPage = lazy(() => import("@/pages/studio/studio-canvas-library"));
const StudioSkillsPage = lazy(() => import("@/pages/studio/studio-skills"));
const StudioPortraitsPage = lazy(() => import("@/pages/studio/studio-portraits"));
const OAuthAuthorizePage = lazy(() => import("@/pages/oauth/authorize"));
const PortraitVerifiedPage = lazy(() => import("@/pages/studio/studio-portraits").then((module) => ({ default: module.PortraitVerifiedPage })));
const AdminPartnersPage = lazy(() => import("@/pages/admin/partners/partners-page"));
const AdminAffiliatesPage = lazy(() => import("@/pages/admin/partners/affiliates-page"));
const StudioHelpPage = lazy(() => import("@/pages/studio/studio-help-pages").then((module) => ({ default: module.StudioHelpPage })));
const StudioTermsPage = lazy(() => import("@/pages/studio/studio-help-pages").then((module) => ({ default: module.StudioTermsPage })));
const StudioAdminPage = lazy(() => import("@/pages/admin/studio/studio-admin-page"));
const ImageWorkbenchPage = lazy(() => import("@/pages/workbench/image-workbench-route"));
const VideoWorkbenchPage = lazy(() => import("@/pages/workbench/video-workbench-page"));
const InspirationsPage = lazy(loadInspirationsPage);
const NotFound = lazy(() => import("@/pages/not-found"));
const CoursePage = lazy(() => import("@/pages/course"));
const SkillsPage = lazy(() => import("@/pages/skills"));
const PluginsPage = lazy(() => import("@/pages/plugins"));
const EagleLibraryPage = lazy(() => import("@/pages/plugins/eagle"));
const TasksPage = lazy(() => import("@/pages/tasks"));
const ProjectsPage = lazy(loadProjectsPage);
const ProjectDetailPage = lazy(loadProjectDetailPage);
const SettingsPage = lazy(() => import("@/pages/settings"));
const TestVoiceRecording = lazy(() => import("@/pages/test-voice-recording"));
const UserLayout = lazy(() => import("@/layouts/user-layout"));
const RequireFeature = lazy(() => import("@/components/auth/require-feature").then((module) => ({ default: module.RequireFeature })));

function deferred(element: ReactNode) {
    return <Suspense fallback={<WorkspaceRouteLoader />}>{element}</Suspense>;
}

function fullScreenDeferred(element: ReactNode) {
    return <Suspense fallback={<FullScreenLoader label="正在打开创作空间" detail="准备当前页面" />}>{element}</Suspense>;
}

/** 根路径：访客看到官网落地页，已登录的直接进入 Studio。 */
function RootEntry() {
    const hydrated = useUserStore((state) => state.hydrated);
    const user = useUserStore((state) => state.user);
    if (!hydrated) return <FullScreenLoader />;
    return user ? <StudioEntryPage /> : <LandingPage />;
}

function AuthenticatedWorkspaceLayout() {
    const { pathname } = useLocation();
    const isCanvasProjectRoute = pathname.startsWith("/canvas/");
    const fallback = isCanvasProjectRoute ? <CanvasRefreshShell /> : <FullScreenLoader label="正在打开创作空间" detail="准备当前页面" />;
    return (
        <RequireAuth allowAnonymous={isGuestWorkspacePath(pathname)}>
            <Suspense fallback={fallback}>
                <UserLayout>
                    <Outlet />
                </UserLayout>
            </Suspense>
        </RequireAuth>
    );
}

/**
 * DEV 专用实验室路由。
 *
 * lazy(() => import(...)) 写在函数体内，而不是模块顶层常量：
 * 生产构建时 import.meta.env.DEV 被替换为 false，本函数随之不可达，
 * 摇树会连同其中的动态 import 一起删除，实验室代码不进入生产依赖图。
 * 若把 lazy 提到模块顶层，动态 import 会被静态分析成真实 chunk 并打进 dist。
 */
function devRoutes() {
    const FolderPreviewLab = lazy(() => import("@/pages/dev/folder-preview-lab"));
    const PrevisReproLab = lazy(() => import("@/pages/dev/previs-repro-lab"));
    return [
        { path: "/dev/folders", element: fullScreenDeferred(<FolderPreviewLab />), errorElement: <RouteErrorPage /> },
        { path: "/dev/previs-repro", element: fullScreenDeferred(<PrevisReproLab />), errorElement: <RouteErrorPage /> },
    ];
}

export const router = createBrowserRouter([
    {
        element: <AuthScene />,
        errorElement: <RouteErrorPage />,
        children: [
            { path: "/login", element: fullScreenDeferred(<LoginPage />) },
            { path: "/register", element: fullScreenDeferred(<RegisterPage />) },
            { path: "/forgot-password", element: fullScreenDeferred(<ForgotPasswordPage />) },
        ],
    },
    { path: "/", element: fullScreenDeferred(<RootEntry />), errorElement: <RouteErrorPage /> },
    { path: "/course", element: fullScreenDeferred(<CoursePage />), errorElement: <RouteErrorPage /> },
    { path: "/share/canvas/:token", element: fullScreenDeferred(<SharedCanvasPage />), errorElement: <RouteErrorPage /> },
    { path: "/u/:handle", element: fullScreenDeferred(<StudioPublicProfilePage />), errorElement: <RouteErrorPage /> },
    { path: "/portrait-verified", element: fullScreenDeferred(<PortraitVerifiedPage />), errorElement: <RouteErrorPage /> },
    { path: "/oauth/authorize", element: <RequireAuth>{fullScreenDeferred(<OAuthAuthorizePage />)}</RequireAuth>, errorElement: <RouteErrorPage /> },
    ...(import.meta.env.DEV ? devRoutes() : []),
    {
        element: <AuthenticatedWorkspaceLayout />,
        errorElement: <RouteErrorPage />,
        children: [
            { path: "/create", element: deferred(<CreatePage />) },
            { path: "/studio", element: <RequireAuth>{deferred(<StudioHomePage />)}</RequireAuth> },
            { path: "/studio/agents", element: <Navigate to="/studio" replace /> },
            { path: "/studio/marketer", element: <Navigate to="/studio" replace /> },
            { path: "/studio/short-drama", element: <RequireAuth>{deferred(<ShortDramaHomePage />)}</RequireAuth> },
            { path: "/studio/short-drama/:projectId", element: <RequireAuth>{deferred(<ShortDramaProjectPage />)}</RequireAuth> },
            ...["promo-reel", "story-animation", "ugc-video", "drama-ads", "viral"].map((agent) => ({ path: `/studio/${agent}`, element: <RequireAuth>{deferred(<AgentStudioPage slug={agent} />)}</RequireAuth> })),
            { path: "/studio/tools", element: <RequireAuth>{deferred(<StudioToolsPage />)}</RequireAuth> },
            { path: "/studio/tools/:toolId", element: <RequireAuth>{deferred(<StudioSpecialtyToolRoute />)}</RequireAuth> },
            ...(["video", "image", "audio", "character"] as const).map((tab) => ({ path: `/studio/${tab}`, element: <RequireAuth>{deferred(<StudioToolsBrowser />)}</RequireAuth> })),
            { path: "/studio/world", element: <Navigate to="/studio/characters" replace /> },
            { path: "/studio/media", element: <RequireAuth>{deferred(<StudioMediaPage />)}</RequireAuth> },
            { path: "/studio/director", element: <RequireAuth>{deferred(<StudioDirectorPage />)}</RequireAuth> },
            { path: "/studio/director/:storyId", element: <RequireAuth>{deferred(<StudioDirectorWorkspace />)}</RequireAuth> },
            { path: "/studio/characters", element: <RequireAuth>{deferred(<StudioCharactersPage />)}</RequireAuth> },
            { path: "/studio/brand", element: <RequireAuth>{deferred(<StudioBrandPage />)}</RequireAuth> },
            { path: "/studio/inspire", element: <RequireAuth>{deferred(<StudioInspirePage />)}</RequireAuth> },
            { path: "/studio/templates", element: <RequireAuth>{deferred(<StudioTemplatesPage />)}</RequireAuth> },
            { path: "/studio/creators", element: <RequireAuth>{deferred(<StudioCreatorsPage />)}</RequireAuth> },
            { path: "/studio/profile", element: <RequireAuth>{deferred(<StudioMyProfileRedirect />)}</RequireAuth> },
            { path: "/studio/u/:handle", element: <RequireAuth>{deferred(<StudioProfilePage />)}</RequireAuth> },
            { path: "/studio/pricing", element: deferred(<StudioPricingPage />) },
            { path: "/studio/mcp", element: deferred(<StudioMcpPage />) },
            { path: "/studio/partner", element: <RequireAuth>{deferred(<StudioPartnerPage />)}</RequireAuth> },
            { path: "/studio/course", element: <RequireAuth>{deferred(<StudioCoursePage />)}</RequireAuth> },
            { path: "/studio/canvas", element: <RequireAuth>{deferred(<StudioCanvasPage />)}</RequireAuth> },
            { path: "/studio/canvas/library", element: <RequireAuth>{deferred(<StudioCanvasLibraryPage />)}</RequireAuth> },
            { path: "/studio/skills", element: <RequireAuth>{deferred(<StudioSkillsPage />)}</RequireAuth> },
            { path: "/studio/settings", element: <RequireAuth>{deferred(<StudioSettingsPage />)}</RequireAuth> },
            { path: "/studio/portraits", element: <RequireAuth>{deferred(<StudioPortraitsPage />)}</RequireAuth> },
            { path: "/studio/help", element: <RequireAuth>{deferred(<StudioHelpPage />)}</RequireAuth> },
            { path: "/studio/terms", element: <RequireAuth>{deferred(<StudioTermsPage />)}</RequireAuth> },
            { path: "/studio/create-image", element: <RequireAuth>{deferred(<StudioToolPage key="create-image" toolId="create-image" />)}</RequireAuth> },
            { path: "/studio/create-video", element: <RequireAuth>{deferred(<StudioToolPage key="create-video" toolId="create-video" />)}</RequireAuth> },
            { path: "/studio/create-audio", element: <RequireAuth>{deferred(<StudioToolPage key="create-audio" toolId="create-audio" />)}</RequireAuth> },
            { path: "/studio/frame-to-video", element: <RequireAuth>{deferred(<StudioToolPage key="frame-to-video" toolId="frame-to-video" />)}</RequireAuth> },
            { path: "/studio/text-to-video", element: <RequireAuth>{deferred(<StudioToolPage key="text-to-video" toolId="text-to-video" />)}</RequireAuth> },
            {
                path: "/toolbox/image",
                element: (
                    <RequireAuth>
                        <RequireFeature feature="imageWorkbenchEnabled">{deferred(<ImageWorkbenchPage />)}</RequireFeature>
                    </RequireAuth>
                ),
            },
            {
                path: "/toolbox/video",
                element: (
                    <RequireAuth>
                        <RequireFeature feature="videoWorkbenchEnabled">{deferred(<VideoWorkbenchPage />)}</RequireFeature>
                    </RequireAuth>
                ),
            },
            { path: "/inspirations", element: deferred(<InspirationsPage />) },
            {
                path: "/tasks",
                element: (
                    <RequireAuth>
                        <RequireFeature feature="taskCenterEnabled">{deferred(<TasksPage />)}</RequireFeature>
                    </RequireAuth>
                ),
            },
            { path: "/assets", element: <RequireAuth>{deferred(<AssetsPage />)}</RequireAuth> },
            { path: "/skills", element: <RequireAuth>{deferred(<SkillsPage />)}</RequireAuth> },
            {
                path: "/plugins",
                element: (
                    <RequireAuth>
                        <RequireFeature feature="pluginCenterEnabled">{deferred(<PluginsPage />)}</RequireFeature>
                    </RequireAuth>
                ),
            },
            {
                path: "/plugins/eagle",
                element: (
                    <RequireAuth>
                        <RequireFeature feature="pluginCenterEnabled">{deferred(<EagleLibraryPage />)}</RequireFeature>
                    </RequireAuth>
                ),
            },
            {
                path: "/wallet",
                element: <RequireAuth>{null}</RequireAuth>,
            },
            { path: "/settings", element: <RequireAuth>{deferred(<SettingsPage />)}</RequireAuth> },
            { path: "/test-voice-recording", element: <RequireAuth>{deferred(<TestVoiceRecording />)}</RequireAuth> },
            {
                path: "/projects",
                element: (
                    <RequireAuth>
                        <RequireFeature feature="shortDramaEnabled">{deferred(<ProjectsPage />)}</RequireFeature>
                    </RequireAuth>
                ),
            },
            {
                path: "/projects/:projectId",
                element: (
                    <RequireAuth>
                        <RequireFeature feature="shortDramaEnabled">{deferred(<ProjectDetailPage />)}</RequireFeature>
                    </RequireAuth>
                ),
            },
            {
                path: "/projects/:projectId/:view",
                element: (
                    <RequireAuth>
                        <RequireFeature feature="shortDramaEnabled">{deferred(<ProjectDetailPage />)}</RequireFeature>
                    </RequireAuth>
                ),
            },
            {
                path: "/projects/:projectId/chapters/:chapterId",
                element: (
                    <RequireAuth>
                        <RequireFeature feature="shortDramaEnabled">{deferred(<ProjectDetailPage />)}</RequireFeature>
                    </RequireAuth>
                ),
            },
            {
                path: "/projects/:projectId/workflow/:unitId/:stage",
                element: (
                    <RequireAuth>
                        <RequireFeature feature="shortDramaEnabled">{deferred(<ProjectDetailPage />)}</RequireFeature>
                    </RequireAuth>
                ),
            },
            { path: "/canvas", element: <RequireAuth>{deferred(<CanvasPage />)}</RequireAuth> },
            {
                path: "/canvas/:id",
                element: (
                    <RequireAuth>
                        <CanvasProjectPage />
                    </RequireAuth>
                ),
            },
            {
                path: "/admin",
                element: <RequireAuth>{deferred(<AdminPage />)}</RequireAuth>,
                children: [
                    { index: true, element: <AnalyticsPage /> },
                    { path: "users", element: <UsersPage /> },
                    { path: "agencies", element: <AgenciesPage /> },
                    { path: "agencies/:id", element: <AgencyDetailPage /> },
                    { path: "agency-clients", element: <AgencyClientsPage /> },
                    { path: "agency-clients/:id", element: <AgencyClientDetailPage /> },
                    { path: "agency-discounts", element: <AgencyDiscountsPage /> },
                    { path: "agency/pool", element: <AgencyPoolPage /> },
                    { path: "agency/prices", element: <AgencyPricesPage /> },
                    { path: "agency/domains", element: <AgencyDomainsPage /> },
                    { path: "agency/staff", element: <AgencyStaffPage /> },
                    { path: "partners", element: <AdminPartnersPage /> },
                    { path: "affiliates", element: <AdminAffiliatesPage /> },
                    { path: "login-logs", element: <LoginLogsPage /> },
                    { path: "channels", element: <ChannelsPage /> },
                    {
                        path: "models",
                        element: (
                            <RequireFeature feature="frontendModelsEnabled">
                                <LogicalModelsPage />
                            </RequireFeature>
                        ),
                    },
                    { path: "plugins", element: <AdminPluginsPage /> },
                    { path: "workbench-tools", element: <WorkbenchToolsPage /> },
                    { path: "skill-curation", element: <SkillCurationPage /> },
                    { path: "payments", element: <AdminPaymentsPage /> },
                    { path: "studio", element: <StudioAdminPage /> },
                    { path: "prompt-templates", element: <StoryboardPromptsPage /> },
                    { path: "storyboard-prompts", element: <Navigate to="/admin/prompt-templates" replace /> },
                    { path: "announcements", element: <AnnouncementsPage /> },
                    { path: "banner-announcements", element: <BannerAnnouncementsPage /> },
                    { path: "agent-lessons", element: <AgentLessonsPage /> },
                    { path: "resources", element: <StorageResourcesPage /> },
                    { path: "credit-operations", element: <CreditOperationsPage /> },
                    { path: "redemption-codes", element: <RedemptionCodesPage /> },
                    { path: "logs", element: <LogsPage /> },
                    { path: "settings", element: <Navigate to="runtime-policy" replace /> },
                    { path: "settings/appearance", element: <AppearanceSettingsPage /> },
                    { path: "settings/drawing-engine", element: <DrawingEngineSettingsPage /> },
                    { path: "settings/billing-currency", element: <BillingCurrencySettingsPage /> },
                    { path: "settings/concurrency", element: <Navigate to="/admin/settings/runtime-policy" replace /> },
                    { path: "settings/runtime-policy", element: <RuntimePolicySettingsPage /> },
                    { path: "settings/features", element: <FeatureAvailabilityPage /> },
                    { path: "settings/access", element: <AccessSettingsPage /> },
                    { path: "settings/email", element: <EmailSettingsPage /> },
                    { path: "settings/storage", element: <StorageSettingsPage /> },
                    { path: "settings/ark-private-assets", element: <ArkPrivateAssetsSettingsPage /> },
                    { path: "settings/response-interception", element: <ResponseInterceptionSettingsPage /> },
                    { path: "settings/third-party", element: <ThirdPartySettingsPage /> },
                    { path: "settings/system-update", element: <SystemUpdatePage /> },
                    { path: "settings/system-performance", element: <SystemPerformancePage /> },
                    { path: "settings/libtv", element: <Navigate to="/admin/settings/third-party" replace /> },
                ],
            },
        ],
    },
    { path: "*", element: fullScreenDeferred(<NotFound />) },
]);
