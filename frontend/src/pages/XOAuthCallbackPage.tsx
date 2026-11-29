import { useTranslation } from 'react-i18next';
import { Loader2 } from 'lucide-react';
import { Button } from '../components/ui/button';
import { useXOAuthCallback } from '../hooks/useXOAuthCallback';

export default function XOAuthCallbackPage() {
    const { t } = useTranslation();
    const { statusMessage, showHomeButton, goHome } = useXOAuthCallback();

    return (
        <div className="min-h-screen flex items-center justify-center bg-background text-foreground p-6">
            <div className="max-w-sm w-full flex flex-col items-center text-center gap-4 p-6 rounded-2xl border border-border bg-card shadow-lg">
                {!showHomeButton && <Loader2 className="w-8 h-8 animate-spin text-primary" />}
                <p className="text-sm font-medium text-foreground">{statusMessage}</p>
                {showHomeButton && (
                        <Button variant="outline" size="sm" onClick={goHome}>
                            {t('auth.backToHome', 'Go to Home')}
                        </Button>
                )}
                    </div>
        </div>
            );
}
