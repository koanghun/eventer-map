import { useState } from 'react';
import { LoadScript } from '@react-google-maps/api';
import { useTranslation } from 'react-i18next';
import { useTheme } from './context/ThemeContext';
import { useLanguage } from './context/LanguageContext';
import { useAuth } from './context/AuthContext';
import { useDocumentMeta } from './hooks/useDocumentMeta';
import UserProfile from './components/common/UserProfile';
import { ArtistNotificationBell } from './components/common/ArtistNotificationBell';
import { ThreadNotificationBell } from './components/common/ThreadNotificationBell';
import DailyVisitCounter from './components/common/DailyVisitCounter';
import MascotStatus from './components/common/MascotStatus';
import ContactLinks from './components/common/ContactLinks';
import AuthPanel from './components/auth/AuthPanel';
import GuideDialog from './components/common/GuideDialog';
import TermsDialog from './components/common/TermsDialog';
import { useLocation, useNavigate, Routes, Route } from 'react-router-dom';
import { Sun, Moon, Map as MapIcon, Loader2, LogIn, CircleHelp } from 'lucide-react';
import { Button } from './components/ui/button';
import { Popover, PopoverContent, PopoverTrigger } from './components/ui/popover';

import MapPage from './pages/MapPage';
import XOAuthCallbackPage from './pages/XOAuthCallbackPage';
import SharedEventRedirectPage from './pages/SharedEventRedirectPage';
import LegalPage from './pages/LegalPage';

export default function AppContent() {
    const { t } = useTranslation();
    const location = useLocation();
    const navigate = useNavigate();

    const { theme, toggleTheme } = useTheme();
    const { language, changeLanguage } = useLanguage();
    const { isAuthenticated, isLoading } = useAuth();
    const [isAuthPanelOpen, setIsAuthPanelOpen] = useState(false);
    const [isGuideOpen, setIsGuideOpen] = useState(false);

    const apiKey = process.env.REACT_APP_GOOGLE_MAPS_API_KEY || '';
    const seoTitle = t('seo.title') || 'Eventer Map';
    const seoDescription = t('seo.description') || '';

    useDocumentMeta(seoTitle, seoDescription);

    if (location.pathname === '/auth/x/callback') {
        return <XOAuthCallbackPage />;
    }

    return (
        <LoadScript googleMapsApiKey={apiKey}>
            <div className="h-screen supports-[height:100dvh]:h-dvh overflow-hidden flex flex-col bg-background text-foreground transition-colors duration-300">

                <header className="sticky top-0 z-50 w-full bg-background/80 backdrop-blur-md border-b border-border shadow-sm px-3 md:px-8 py-2 md:py-3 flex justify-between items-center gap-2 md:gap-4 transition-all duration-300">
                    <div className="flex-1 min-w-0 flex items-center gap-1 min-[480px]:gap-2 md:gap-4 justify-start">
                        <div className="flex items-center gap-1.5 md:gap-2 min-w-0 md:shrink-0">
                            <MapIcon className="w-6 h-6 text-primary shrink-0" />
                            {/* 좁은 화면에서는 몇 글자만 남으므로 아이콘만 보인다 */}
                            <h1 className="text-base md:text-2xl font-bold text-primary tracking-tight truncate max-[479px]:sr-only">
                                {t('header.title')}
                            </h1>
                            <span className="px-2 py-0.5 rounded-full bg-primary/10 text-primary text-[10px] font-bold uppercase tracking-wider mx-2 animate-pulse hidden 2xl:inline-block">
                                Preview
                            </span>
                        </div>
                        <MascotStatus />
                        <p className="text-sm text-muted-foreground hidden min-[1900px]:block">{t('header.subtitle')}</p>
                    </div>

                    <div className="flex-1 hidden lg:flex justify-center">
                        <div className="flex items-center gap-2">
                            <Button
                                variant="default"
                                size="sm"
                                onClick={() => navigate(`/${location.search}`)}
                                className="rounded-full h-8 px-4"
                            >
                                <MapIcon className="w-4 h-4 mr-2" />
                                {t('nav.map', 'Map')}
                            </Button>
                        </div>
                    </div>

                    <div className="md:flex-1 shrink-0 flex items-center justify-end gap-1 md:gap-3">
                        <Button
                            variant="ghost"
                            size="icon"
                            className="rounded-full w-9 h-9"
                            title={t('header.guide')}
                            aria-label={t('header.guide')}
                            onClick={() => setIsGuideOpen(true)}
                        >
                            <CircleHelp className="w-5 h-5" />
                        </Button>

                        <select
                            value={language}
                            onChange={(e) => changeLanguage(e.target.value as 'ko' | 'ja' | 'en' | 'zh')}
                            className="h-9 w-14 md:w-auto max-md:appearance-none max-md:text-center px-0.5 md:px-3 py-1 bg-background border border-input rounded-md text-sm shadow-sm hover:bg-muted focus:outline-none focus:ring-1 focus:ring-ring transition-colors cursor-pointer"
                        >
                            <option value="ja">{t('language.ja')}</option>
                            <option value="ko">{t('language.ko')}</option>
                            <option value="en">{t('language.en', 'English')}</option>
                            <option value="zh">{t('language.zh', '中文')}</option>
                        </select>

                        <Button variant="outline" size="icon" onClick={toggleTheme} className="rounded-full w-9 h-9" title={t('header.themeToggle')}>
                            {theme === 'dark' ? <Sun className="w-4 h-4" /> : <Moon className="w-4 h-4" />}
                        </Button>

                        {isLoading ? (
                            <div className="flex items-center gap-2 text-muted-foreground mr-2">
                                <Loader2 className="w-4 h-4 animate-spin text-primary" />
                                <span className="text-sm">...</span>
                            </div>
                        ) : isAuthenticated ? (
                            <div className="flex items-center gap-2">
                                <ThreadNotificationBell />
                                <ArtistNotificationBell />
                                <UserProfile />
                            </div>
                        ) : (
                            <Popover open={isAuthPanelOpen} onOpenChange={setIsAuthPanelOpen}>
                                <PopoverTrigger asChild>
                                    <Button
                                        variant={isAuthPanelOpen ? "default" : "outline"}
                                        size="sm"
                                        className="rounded-full h-9 px-2.5 md:px-4"
                                    >
                                        <LogIn className="w-4 h-4 min-[360px]:mr-1 md:mr-2" />
                                        <span className="max-[359px]:sr-only">{t('auth.login', 'Login')}</span>
                                    </Button>
                                </PopoverTrigger>
                                <PopoverContent
                                    className="w-[340px] p-4 md:p-6 bg-popover text-popover-foreground border border-border shadow-xl rounded-2xl mt-2"
                                    align="end"
                                >
                                    <AuthPanel onClose={() => setIsAuthPanelOpen(false)} />
                                </PopoverContent>
                            </Popover>
                        )}
                    </div>
                </header>

                <GuideDialog open={isGuideOpen} onOpenChange={setIsGuideOpen} />
                <TermsDialog />

                <Routes>
                    <Route path="/" element={<MapPage />} />
                    <Route path="/e/:eventId" element={<SharedEventRedirectPage />} />
                    <Route path="/terms" element={<LegalPage doc="terms" />} />
                    <Route path="/privacy" element={<LegalPage doc="privacy" />} />
                </Routes>

                <footer className="hidden md:flex shrink-0 flex-col gap-1 border-t border-border px-8 py-1.5">
                    <p className="text-xs text-muted-foreground">{seoDescription}</p>
                    <div className="flex items-center justify-between gap-4">
                        <ContactLinks />
                        <DailyVisitCounter />
                    </div>
                </footer>
            </div>
        </LoadScript>
    );
}
